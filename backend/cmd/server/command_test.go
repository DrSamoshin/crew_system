package main

import (
	"context"
	"errors"
	"testing"

	"github.com/DrSamoshin/crew_system/backend/internal/audit"
	"github.com/DrSamoshin/crew_system/backend/internal/dbtest"
	"github.com/DrSamoshin/crew_system/backend/internal/feature"
)

func TestCommandAdminGrantGrantsAnExistingUser(t *testing.T) {
	pool := dbtest.New(t)
	ctx := context.Background()
	const userID = "00000000-0000-0000-0000-0000000000d1"
	if _, err := pool.Exec(ctx, `INSERT INTO users (id, display_name, created_at, updated_at)
		VALUES ($1, 'Owner', now(), now())`, userID); err != nil {
		t.Fatalf("insert user: %v", err)
	}
	connect := func(context.Context) (audit.Beginner, func(), error) {
		return pool, func() {}, nil
	}
	if err := command(ctx, feature.Flags{SignIn: true}, []string{"admin", "grant", userID},
		connect); err != nil {
		t.Fatalf("command: %v", err)
	}
	var n int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM platform_assignments pa
		JOIN roles r ON r.id = pa.role_id
		WHERE r.level = 'platform' AND r.name = 'Administrator' AND pa.user_id = $1`, userID).Scan(&n); err != nil {
		t.Fatalf("count: %v", err)
	}
	if n != 1 {
		t.Errorf("Administrator assignments = %d, want 1", n)
	}
}

// connectNever fails the test if a command reaches the database.
func connectNever(t *testing.T) func(context.Context) (audit.Beginner, func(), error) {
	return func(context.Context) (audit.Beginner, func(), error) {
		t.Fatal("the command connected to the database")
		return nil, nil, nil
	}
}

func TestCommandAdminGrantIsHiddenWhileSignInIsOff(t *testing.T) {
	err := command(context.Background(), feature.Flags{SignIn: false},
		[]string{"admin", "grant", "00000000-0000-0000-0000-000000000001"}, connectNever(t))
	if !errors.Is(err, errUsage) {
		t.Errorf("command() error = %v, want %v", err, errUsage)
	}
}

func TestCommandUnknownIsRefused(t *testing.T) {
	for _, args := range [][]string{{"admin"}, {"admin", "grant"}, {"admin", "revoke", "x"}, {"serve"}} {
		err := command(context.Background(), feature.Flags{SignIn: true}, args, connectNever(t))
		if !errors.Is(err, errUsage) {
			t.Errorf("command(%v) error = %v, want %v", args, err, errUsage)
		}
	}
}

func TestCommandAdminGrantRefusesABadUserID(t *testing.T) {
	err := command(context.Background(), feature.Flags{SignIn: true},
		[]string{"admin", "grant", "not-a-uuid"}, connectNever(t))
	if err == nil || errors.Is(err, errUsage) {
		t.Errorf("command() error = %v, want a bad user id", err)
	}
}
