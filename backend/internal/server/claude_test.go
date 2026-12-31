package server

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/DrSamoshin/crew_system/backend/internal/gen/api"
	"github.com/DrSamoshin/crew_system/backend/internal/token"
)

const claudePublicURL = "https://app.crewservices.org"

func claudeHandler(on bool) http.Handler {
	signer, _ := token.NewSigner([]byte("token key of thirty-two bytes!!!"), 0)
	s := New(pinger{}, "abc").WithOrgs(&Orgs{PublicURL: claudePublicURL, Tokens: signer})
	if on {
		s.WithClaude()
	}
	return Handler(s, web)
}

func get(h http.Handler, method, target string) *httptest.ResponseRecorder {
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
	return rec
}

func TestAnUnauthorisedMCPRequestNamesTheResourceMetadata(t *testing.T) {
	h := claudeHandler(true)
	for _, method := range []string{http.MethodPost, http.MethodGet} {
		rec := get(h, method, "/mcp")
		if rec.Code != http.StatusUnauthorized {
			t.Fatalf("%s /mcp: status %d, want 401", method, rec.Code)
		}
		want := `Bearer resource_metadata="https://app.crewservices.org/.well-known/oauth-protected-resource"`
		if got := rec.Header().Get("WWW-Authenticate"); got != want {
			t.Errorf("WWW-Authenticate = %q, want %q", got, want)
		}
	}
	// A token that is not a connection's — here not even a token — is refused with the same address.
	r := httptest.NewRequest(http.MethodPost, "/mcp", nil)
	r.Header.Set("Authorization", "Bearer anything")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	if rec.Code != http.StatusUnauthorized {
		t.Errorf("with a token: status %d, want 401", rec.Code)
	}
}

func TestTheProtectedResourceMetadata(t *testing.T) {
	rec := get(claudeHandler(true), http.MethodGet, "/.well-known/oauth-protected-resource")
	if rec.Code != http.StatusOK || rec.Header().Get("Content-Type") != "application/json" {
		t.Fatalf("status %d, type %q", rec.Code, rec.Header().Get("Content-Type"))
	}
	var doc struct {
		Resource             string   `json:"resource"`
		AuthorizationServers []string `json:"authorization_servers"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc.Resource != claudePublicURL+"/mcp" || !slices.Equal(doc.AuthorizationServers, []string{claudePublicURL}) {
		t.Errorf("document = %+v", doc)
	}
}

func TestTheAuthorizationServerMetadata(t *testing.T) {
	rec := get(claudeHandler(true), http.MethodGet, "/.well-known/oauth-authorization-server")
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d", rec.Code)
	}
	var doc struct {
		Issuer                            string   `json:"issuer"`
		AuthorizationEndpoint             string   `json:"authorization_endpoint"`
		TokenEndpoint                     string   `json:"token_endpoint"`
		ResponseTypesSupported            []string `json:"response_types_supported"`
		GrantTypesSupported               []string `json:"grant_types_supported"`
		CodeChallengeMethodsSupported     []string `json:"code_challenge_methods_supported"`
		TokenEndpointAuthMethodsSupported []string `json:"token_endpoint_auth_methods_supported"`
		ClientIDMetadataDocumentSupported bool     `json:"client_id_metadata_document_supported"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&doc); err != nil {
		t.Fatal(err)
	}
	if doc.Issuer != claudePublicURL || doc.AuthorizationEndpoint != claudePublicURL+"/oauth/authorize" ||
		doc.TokenEndpoint != claudePublicURL+"/oauth/token" {
		t.Errorf("endpoints = %+v", doc)
	}
	if !slices.Equal(doc.CodeChallengeMethodsSupported, []string{"S256"}) {
		t.Errorf("code challenge methods = %v, want S256 only", doc.CodeChallengeMethodsSupported)
	}
	if !slices.Equal(doc.ResponseTypesSupported, []string{"code"}) ||
		!slices.Equal(doc.GrantTypesSupported, []string{"authorization_code", "refresh_token"}) ||
		!slices.Equal(doc.TokenEndpointAuthMethodsSupported, []string{"none"}) {
		t.Errorf("flow = %+v", doc)
	}
	if !doc.ClientIDMetadataDocumentSupported {
		t.Error("client metadata documents are not declared")
	}
}

func TestClaudeIsNotServedWithTheFlagOff(t *testing.T) {
	h := claudeHandler(false)
	for _, path := range []string{"/mcp", "/.well-known/oauth-protected-resource", "/.well-known/oauth-authorization-server", "/oauth/token"} {
		if rec := get(h, http.MethodGet, path); rec.Code != http.StatusNotFound {
			t.Errorf("%s: status %d, want 404", path, rec.Code)
		}
	}
	// The documents answer GET only.
	if rec := get(claudeHandler(true), http.MethodPost, "/.well-known/oauth-authorization-server"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST metadata: status %d, want 405", rec.Code)
	}
}

func TestClaudeReadsOnlyWhatIsReleased(t *testing.T) {
	r := New(pinger{}, "abc").WithOrgs(&Orgs{}).claudeReader()
	if r.Points != nil || r.Employees != nil || r.Employee != nil || r.Roles != nil || r.Week != nil ||
		r.Calendar != nil || r.MyCalendar != nil || r.Balance != nil {
		t.Error("a tool is offered while its feature is off")
	}
	r = New(pinger{}, "abc").WithOrgs(&Orgs{}).WithPoints().WithStaff().WithRoles().WithShifts().WithCalendar().
		WithAbsences().claudeReader()
	if r.Points == nil || r.Employees == nil || r.Employee == nil || r.Roles == nil || r.Week == nil ||
		r.Calendar == nil || r.MyCalendar == nil || r.Balance == nil {
		t.Errorf("reader = %+v, want every tool while its feature is on", r)
	}
}

func TestClaudeHearsAnEmployeeWithoutEmailOrInvitation(t *testing.T) {
	email := "ann@example.com"
	linked := claudeCard(api.EmployeeCard{Name: "Ann", Account: api.EmployeeCardAccountLinked,
		User: &api.EmployeeUser{Name: "Ann K", Email: &email}})
	invited := claudeCard(api.EmployeeCard{Name: "Ben", Account: api.EmployeeCardAccountInvited,
		Invitation: &api.EmployeeInvitationState{Code: "K7Q2M9XW4H", Link: "https://crew.example/invite/K7Q2M9XW4H"}})
	for _, card := range []api.EmployeeCard{linked, invited} {
		b, err := json.Marshal(card)
		if err != nil {
			t.Fatal(err)
		}
		if got := string(b); strings.Contains(got, "example") || strings.Contains(got, "K7Q2M9XW4H") ||
			strings.Contains(got, `"user"`) || strings.Contains(got, `"invitation"`) {
			t.Errorf("card = %s, want neither the email nor the invitation", got)
		}
	}
	if linked.Account != api.EmployeeCardAccountLinked || invited.Account != api.EmployeeCardAccountInvited ||
		linked.Name != "Ann" {
		t.Errorf("linked %+v, invited %+v: want the name and whether an account is linked or invited", linked, invited)
	}
}

func TestClaudeReadsMoneyOnlyWhileReleased(t *testing.T) {
	m := New(pinger{}, "abc").WithOrgs(&Orgs{}).claudeReader().Money
	if m.Payroll != nil || m.EmployeePayroll != nil || m.MyPayroll != nil || m.Costs != nil || m.Equipment != nil ||
		m.EquipmentCard != nil || m.MonthReport != nil || m.Currency != "" {
		t.Error("a tool of money is offered while its feature is off")
	}
	m = New(pinger{}, "abc").WithOrgs(&Orgs{}).WithPayroll().WithCosts().WithEquipment().WithMonthReport().
		WithMonthEconomics().WithCurrency("EUR").claudeReader().Money
	if m.Payroll == nil || m.EmployeePayroll == nil || m.MyPayroll == nil || m.Costs == nil || m.Equipment == nil ||
		m.EquipmentCard == nil || m.MonthReport == nil || m.Currency != "EUR" {
		t.Errorf("money = %+v, want every tool while its feature is on", m)
	}
	// The profit of the month needs the costs endpoints, as its endpoint does.
	if New(pinger{}, "abc").WithOrgs(&Orgs{}).WithMonthReport().WithMonthEconomics().claudeReader().MonthReport != nil {
		t.Error("the profit of the month is offered without costs")
	}
}

func TestClaudeRefusesAWrongCostFilter(t *testing.T) {
	m := New(pinger{}, "abc").WithOrgs(&Orgs{}).WithCosts().claudeMoney()
	for _, args := range [][3]string{{"November", "", ""}, {"2026-11", "Gedimino 12", ""}, {"2026-11", "", "rent"}} {
		if _, err := m.Costs(t.Context(), nil, args[0], args[1], args[2]); err == nil ||
			!strings.Contains(err.Error(), "must be") {
			t.Errorf("Costs(%q): error %v, want a sentence that says how to ask", args, err)
		}
	}
}
