package gql_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"example.com/garnish/app/server/gql"
)

// fixedOp is a test Operation with a static document and empty vars.
type fixedOp struct{ doc string }

func (o fixedOp) GraphQL() string      { return o.doc }
func (o fixedOp) Vars() map[string]any { return nil }

// validateOp wraps fixedOp and adds a Validate() method.
type validateOp struct {
	fixedOp
	err error
}

func (o validateOp) Validate() error { return o.err }

// gqlSrv starts a test server that returns resp as the JSON body.
func gqlSrv(t *testing.T, resp string, status int) *httptest.Server {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, resp)
	}))
	t.Cleanup(srv.Close)
	return srv
}

func TestRunDecodesTypedResult(t *testing.T) {
	srv := gqlSrv(t, `{"data":{"createFoo":{"id":"abc"}}}`, 200)
	c := gql.New(srv.URL, "")

	type Result struct {
		CreateFoo struct {
			ID string `json:"id"`
		} `json:"createFoo"`
	}
	res, err := gql.Run[Result](context.Background(), c, fixedOp{`mutation{createFoo{id}}`})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.CreateFoo.ID != "abc" {
		t.Errorf("ID = %q, want %q", res.CreateFoo.ID, "abc")
	}
}

func TestRunValidatorShortCircuits(t *testing.T) {
	// Server should never be hit when Validate() fails.
	callCount := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		callCount++
		w.WriteHeader(200)
		_, _ = io.WriteString(w, `{"data":{}}`)
	}))
	t.Cleanup(srv.Close)

	c := gql.New(srv.URL, "")
	op := validateOp{fixedOp{"mutation{}"}, errors.New("title required")}

	_, err := gql.Run[any](context.Background(), c, op)
	if err == nil {
		t.Fatal("expected ValidationError, got nil")
	}
	var ve *gql.ValidationError
	if !errors.As(err, &ve) {
		t.Fatalf("err type = %T, want *gql.ValidationError", err)
	}
	if callCount != 0 {
		t.Errorf("server was called %d times, want 0", callCount)
	}
}

func TestRunGraphQLError(t *testing.T) {
	srv := gqlSrv(t, `{"errors":[{"message":"permission denied"}]}`, 200)
	c := gql.New(srv.URL, "")

	_, err := gql.Run[any](context.Background(), c, fixedOp{"query{}"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var ge *gql.GraphQLError
	if !errors.As(err, &ge) {
		t.Fatalf("err type = %T, want *gql.GraphQLError", err)
	}
	if ge.Message != "permission denied" {
		t.Errorf("Message = %q, want %q", ge.Message, "permission denied")
	}
}

func TestRunTransportError(t *testing.T) {
	srv := gqlSrv(t, "not json", 500)
	c := gql.New(srv.URL, "")

	_, err := gql.Run[any](context.Background(), c, fixedOp{"query{}"})
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var te *gql.TransportError
	if !errors.As(err, &te) {
		t.Fatalf("err type = %T, want *gql.TransportError", err)
	}
}

func TestExecute401IsAuthError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = io.WriteString(w, "auth: unrecognised API key")
	}))
	t.Cleanup(srv.Close)

	c := gql.New(srv.URL, "stale-key")
	_, err := c.Execute(context.Background(), "query{}", nil)
	if err == nil {
		t.Fatal("expected error, got nil")
	}
	var ae gql.AuthError
	if !errors.As(err, &ae) {
		t.Fatalf("err type = %T, want gql.AuthError", err)
	}
	if !strings.Contains(string(ae), "unrecognised API key") {
		t.Errorf("AuthError = %q, want server body", string(ae))
	}
}

func TestClientSendsAuthHeader(t *testing.T) {
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{}}`)
	}))
	t.Cleanup(srv.Close)

	c := gql.New(srv.URL, "my-key")
	_, _ = gql.Run[any](context.Background(), c, fixedOp{"query{}"})
	if gotAuth != "Bearer my-key" {
		t.Errorf("Authorization = %q, want %q", gotAuth, "Bearer my-key")
	}
}

func TestClientVarsAreSent(t *testing.T) {
	var gotVars map[string]json.RawMessage
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct {
			Variables map[string]json.RawMessage `json:"variables"`
		}
		b, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(b, &body)
		gotVars = body.Variables
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"data":{}}`)
	}))
	t.Cleanup(srv.Close)

	op := varsOp{"query($x:String!){foo(x:$x)}", map[string]any{"x": "hello"}}
	c := gql.New(srv.URL, "")
	_, _ = gql.Run[any](context.Background(), c, op)
	xRaw, ok := gotVars["x"]
	if !ok {
		t.Fatal("variable x not sent")
	}
	var x string
	_ = json.Unmarshal(xRaw, &x)
	if x != "hello" {
		t.Errorf("x = %q, want %q", x, "hello")
	}
}

type varsOp struct {
	doc  string
	vars map[string]any
}

func (o varsOp) GraphQL() string      { return o.doc }
func (o varsOp) Vars() map[string]any { return o.vars }
