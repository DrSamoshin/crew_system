package claude

import (
	"context"
	"errors"
	"net/url"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

const (
	audience = "https://app.crewservices.org/mcp"
	// The verifier whose S256 is challengeS256 (RFC 7636, appendix B).
	verifierOK = "dBjftJeZ4CVP-mB92K27uhbUJU1p1r_wW1gFWFOEjXk"
)

func signer(t *testing.T) *token.Signer {
	t.Helper()
	s, err := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

// allowed has Ann allow Claude at now and returns the code and the connection.
func allowed(t *testing.T, pool *pgxpool.Pool) (string, pgtype.UUID) {
	t.Helper()
	back, err := Allow(context.Background(), pool, stub{}, uuid(t, ann), request(claudeID, claudeReturn), "", now)
	if err != nil {
		t.Fatal(err)
	}
	u, _ := url.Parse(back)
	var id pgtype.UUID
	if err := pool.QueryRow(context.Background(), `SELECT id FROM connections WHERE revoked_at IS NULL
		AND user_id = $1 AND client_id = $2`, ann, claudeID).Scan(&id); err != nil {
		t.Fatal(err)
	}
	return u.Query().Get("code"), id
}

func revokedAt(t *testing.T, pool *pgxpool.Pool, id pgtype.UUID) pgtype.Timestamptz {
	t.Helper()
	var at pgtype.Timestamptz
	if err := pool.QueryRow(context.Background(), `SELECT revoked_at FROM connections WHERE id = $1`, id).Scan(&at); err != nil {
		t.Fatal(err)
	}
	return at
}

func TestTheCodeIsExchangedForTokens(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	code, id := allowed(t, pool)
	at := now.Add(30 * time.Second)
	got, err := Exchange(ctx, pool, signer(t), audience, claudeID, code, claudeReturn, verifierOK, at)
	if err != nil {
		t.Fatal(err)
	}
	if got.ExpiresIn != 60*time.Minute || got.Refresh == "" {
		t.Errorf("tokens = %+v", got)
	}
	user, conn, err := signer(t).Connection(got.Access, audience, at)
	if err != nil || user != ann || conn != uuidString(id) {
		t.Errorf("access token names %q %q %v, want Ann and the connection", user, conn, err)
	}
	if _, err := signer(t).User(got.Access, at); err == nil {
		t.Error("the access token reaches the API")
	}
	var refresh pgtype.Text
	var expires time.Time
	if err := pool.QueryRow(ctx, `SELECT refresh_hash, expires_at FROM connections WHERE id = $1`, id).Scan(&refresh,
		&expires); err != nil {
		t.Fatal(err)
	}
	if refresh.String != HashCode(got.Refresh) || !expires.Equal(at.Add(30*24*time.Hour)) {
		t.Errorf("connection: refresh %v, expires %v; want the token's hash and 30 days on", refresh, expires)
	}
	if n := count(t, pool, `SELECT count(*) FROM connections WHERE refresh_hash = $1`, got.Refresh); n != 0 {
		t.Error("the refresh token is stored as it is")
	}
	if n := count(t, pool, `SELECT count(*) FROM authorisation_codes WHERE used_at = $1`, at); n != 1 {
		t.Error("the code is not marked used")
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action <> 'allowClaude'`); n != 0 {
		t.Errorf("the exchange wrote %d records, want none", n)
	}
}

func TestAnyMismatchRefusesTheCode(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	code, id := allowed(t, pool)
	s := signer(t)
	for name, try := range map[string]func() error{
		"another verifier": func() error {
			_, err := Exchange(ctx, pool, s, audience, claudeID, code, claudeReturn, verifierOK[1:]+"x", now)
			return err
		},
		"no verifier": func() error {
			_, err := Exchange(ctx, pool, s, audience, claudeID, code, claudeReturn, "", now)
			return err
		},
		"the challenge as the verifier": func() error {
			_, err := Exchange(ctx, pool, s, audience, claudeID, code, claudeReturn, challengeS256, now)
			return err
		},
		"another application": func() error {
			_, err := Exchange(ctx, pool, s, audience, codeID, code, claudeReturn, verifierOK, now)
			return err
		},
		"another return address": func() error {
			_, err := Exchange(ctx, pool, s, audience, claudeID, code, claudeReturn+"/", verifierOK, now)
			return err
		},
		"after its minute": func() error {
			_, err := Exchange(ctx, pool, s, audience, claudeID, code, claudeReturn, verifierOK, now.Add(time.Minute))
			return err
		},
		"an unknown code": func() error {
			_, err := Exchange(ctx, pool, s, audience, claudeID, code+"x", claudeReturn, verifierOK, now)
			return err
		},
	} {
		if err := try(); !errors.Is(err, ErrInvalidGrant) {
			t.Errorf("%s: %v, want %v", name, err, ErrInvalidGrant)
		}
	}
	// None of them used the code or ended the connection.
	if revokedAt(t, pool, id).Valid {
		t.Error("a mismatch revoked the connection")
	}
	if _, err := Exchange(ctx, pool, s, audience, claudeID, code, claudeReturn, verifierOK, now); err != nil {
		t.Errorf("the code after the mismatches: %v", err)
	}
}

func TestACodeUsedTwiceRevokesTheConnection(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	code, id := allowed(t, pool)
	s := signer(t)
	first, err := Exchange(ctx, pool, s, audience, claudeID, code, claudeReturn, verifierOK, now)
	if err != nil {
		t.Fatal(err)
	}
	again := now.Add(10 * time.Second)
	if _, err := Exchange(ctx, pool, s, audience, claudeID, code, claudeReturn, verifierOK, again); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("the code again: %v, want %v", err, ErrInvalidGrant)
	}
	if at := revokedAt(t, pool, id); !at.Valid || !at.Time.Equal(again) {
		t.Errorf("revoked_at = %v, want the second exchange", at)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'claudeDisconnected' AND user_id = $1
		AND target_id = $2 AND org_id IN ($3, $4)`, ann, id, alpha, beta); n != 2 {
		t.Errorf("disconnected records = %d, want one for each organisation", n)
	}
	// The tokens of the first exchange are dead with it, and a third try records nothing more.
	if _, err := Refresh(ctx, pool, s, audience, claudeID, first.Refresh, again); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("refresh of a revoked connection: %v", err)
	}
	if _, err := Exchange(ctx, pool, s, audience, claudeID, code, claudeReturn, verifierOK, again); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("the code a third time: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'claudeDisconnected'`); n != 2 {
		t.Errorf("disconnected records = %d, want still 2", n)
	}
}

func TestARefreshRotatesTheToken(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	code, id := allowed(t, pool)
	s := signer(t)
	first, err := Exchange(ctx, pool, s, audience, claudeID, code, claudeReturn, verifierOK, now)
	if err != nil {
		t.Fatal(err)
	}
	day := now.Add(24 * time.Hour)
	second, err := Refresh(ctx, pool, s, audience, claudeID, first.Refresh, day)
	if err != nil {
		t.Fatal(err)
	}
	if second.Refresh == first.Refresh || second.Access == "" {
		t.Errorf("tokens = %+v", second)
	}
	if _, conn, err := s.Connection(second.Access, audience, day); err != nil || conn != uuidString(id) {
		t.Errorf("the new access token names %q %v", conn, err)
	}
	var refresh, previous pgtype.Text
	var expires time.Time
	if err := pool.QueryRow(ctx, `SELECT refresh_hash, previous_refresh_hash, expires_at FROM connections WHERE id = $1`,
		id).Scan(&refresh, &previous, &expires); err != nil {
		t.Fatal(err)
	}
	if refresh.String != HashCode(second.Refresh) || previous.String != HashCode(first.Refresh) ||
		!expires.Equal(day.Add(30*24*time.Hour)) {
		t.Errorf("after the refresh: %v %v %v", refresh, previous, expires)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action <> 'allowClaude'`); n != 0 {
		t.Errorf("the refresh wrote %d records, want none", n)
	}
	// Another application with the token is refused and ends nothing.
	if _, err := Refresh(ctx, pool, s, audience, codeID, second.Refresh, day); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("another application: %v", err)
	}
	if revokedAt(t, pool, id).Valid {
		t.Error("another application's try revoked the connection")
	}
}

func TestThePreviousRefreshTokenAgainRevokesTheConnection(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	code, id := allowed(t, pool)
	s := signer(t)
	first, _ := Exchange(ctx, pool, s, audience, claudeID, code, claudeReturn, verifierOK, now)
	second, err := Refresh(ctx, pool, s, audience, claudeID, first.Refresh, now.Add(time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	stolen := now.Add(2 * time.Hour)
	if _, err := Refresh(ctx, pool, s, audience, claudeID, first.Refresh, stolen); !errors.Is(err, ErrInvalidGrant) {
		t.Fatalf("the previous token: %v, want %v", err, ErrInvalidGrant)
	}
	if at := revokedAt(t, pool, id); !at.Time.Equal(stolen) {
		t.Errorf("revoked_at = %v", at)
	}
	if n := count(t, pool, `SELECT count(*) FROM audit_records WHERE action = 'claudeDisconnected' AND target_id = $1
		AND org_id IN ($2, $3)`, id, alpha, beta); n != 2 {
		t.Errorf("disconnected records = %d, want one for each organisation", n)
	}
	// The current token died with the connection.
	if _, err := Refresh(ctx, pool, s, audience, claudeID, second.Refresh, stolen); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("the current token after the revocation: %v", err)
	}
}

func TestAnEndedConnectionGetsNoToken(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := signer(t)

	// Expired: 30 days without a refresh.
	code, _ := allowed(t, pool)
	tokens, _ := Exchange(ctx, pool, s, audience, claudeID, code, claudeReturn, verifierOK, now)
	if _, err := Refresh(ctx, pool, s, audience, claudeID, tokens.Refresh, now.Add(30*24*time.Hour)); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("an expired connection: %v", err)
	}

	// Revoked: replaced by connecting again, before or after its code was exchanged.
	later := now.Add(time.Hour)
	code2, _ := allowedAt(t, pool, later)
	tokens2, _ := Exchange(ctx, pool, s, audience, claudeID, code2, claudeReturn, verifierOK, later)
	code3, _ := allowedAt(t, pool, later.Add(time.Second))
	if _, err := Refresh(ctx, pool, s, audience, claudeID, tokens2.Refresh, later.Add(2*time.Second)); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("a replaced connection: %v", err)
	}
	if _, err := allowedAt(t, pool, later.Add(3*time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err := Exchange(ctx, pool, s, audience, claudeID, code3, claudeReturn, verifierOK, later.Add(4*time.Second)); !errors.Is(err, ErrInvalidGrant) {
		t.Errorf("the code of a replaced connection: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM connections WHERE refresh_hash IS NOT NULL AND revoked_at IS NULL`); n != 0 {
		t.Errorf("%d connections never exchanged or ended still hold a refresh token", n)
	}
}

// allowedAt has Ann allow Claude at the time given and returns the code.
func allowedAt(t *testing.T, pool *pgxpool.Pool, at time.Time) (string, error) {
	t.Helper()
	back, err := Allow(context.Background(), pool, stub{}, uuid(t, ann), request(claudeID, claudeReturn), "", at)
	if err != nil {
		return "", err
	}
	u, _ := url.Parse(back)
	return u.Query().Get("code"), nil
}

func TestAReplayRevokesWhateverTheVerifier(t *testing.T) {
	pool := fixture(t)
	ctx := context.Background()
	s := signer(t)
	for _, v := range []string{"", "short", verifierOK[1:] + "x"} {
		code, id := allowed(t, pool)
		if _, err := Exchange(ctx, pool, s, audience, claudeID, code, claudeReturn, verifierOK, now); err != nil {
			t.Fatal(err)
		}
		if _, err := Exchange(ctx, pool, s, audience, claudeID, code, claudeReturn, v, now); !errors.Is(err, ErrInvalidGrant) {
			t.Errorf("replay with verifier %q: %v", v, err)
		}
		if !revokedAt(t, pool, id).Valid {
			t.Errorf("replay with verifier %q left the connection", v)
		}
	}
}
