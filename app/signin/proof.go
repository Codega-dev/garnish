package signin

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"sync"
	"time"

	"example.com/garnish/app/server/authconn"
)

// ProofRequest asks for one signing proof.
type ProofRequest struct {
	// App is the application's name, as in Request.
	App string
	// Origin is the server's ("https://omni.example").
	Origin string
	// Key is the person's key. It says whose proof this is to be; signing in again
	// is what makes the proof.
	Key string
	// Connection is the sign-in connection the person uses, "" when it is not known:
	// then the server's only one is taken.
	Connection string
}

// proofTimeout is how long the person has: the server gives them ten minutes.
const proofTimeout = 10 * time.Minute

// ProofAttemptKey is the name under which Prove notes, in the sessionStorage of the
// window it opens, the channel that waits for the proof.
func ProofAttemptKey(app string) string { return app + "_sign_attempt" }

var errSlow = errors.New("the sign-in took too long; try again")

// attempt is one Prove. Its done runs once, or never after a cancel.
type attempt struct {
	ctx  context.Context
	stop context.CancelFunc
	once sync.Once
	done func(proof string, err error)
}

func newAttempt(done func(string, error)) *attempt {
	a := &attempt{done: done}
	a.ctx, a.stop = context.WithTimeout(context.Background(), proofTimeout)
	return a
}

func (a *attempt) finish(proof string, err error) {
	a.once.Do(func() {
		a.stop()
		a.done(proof, err)
	})
}

// cancel ends the attempt; whatever it still brings is dropped.
func (a *attempt) cancel() {
	a.once.Do(a.stop)
}

// answered takes what came back from the server in an address.
func (a *attempt) answered(proof, code string) {
	switch {
	case code != "":
		a.finish("", refusal(code))
	case proof == "":
		a.finish("", errors.New("the sign-in did not work; try again"))
	default:
		a.finish(proof, nil)
	}
}

// begin asks the server for the address at which the person signs in again.
// Whoever signs in there comes back to redirect.
func (r ProofRequest) begin(ctx context.Context, redirect string) (string, error) {
	connection, err := r.connection(ctx)
	if err != nil {
		return "", err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	body, _ := json.Marshal(map[string]string{"connection": connection, "redirect": redirect})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, r.Origin+"/auth/sign/oidc/start", bytes.NewReader(body))
	if err != nil {
		return "", errors.New("the server's address is not valid")
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+r.Key)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", errSilent
	}
	defer res.Body.Close()
	var out struct{ URL, Code string }
	raw, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if err != nil {
		return "", errSilent
	}
	_ = json.Unmarshal(raw, &out) // an answer that is no JSON has no code either
	switch {
	case out.Code != "":
		return "", refusal(out.Code)
	case res.StatusCode == http.StatusUnauthorized:
		return "", errors.New("the server does not know you any more; sign in to it first")
	case res.StatusCode == http.StatusNotFound, res.StatusCode == http.StatusMethodNotAllowed:
		return "", errUnavailable
	case res.StatusCode != http.StatusOK:
		return "", fmt.Errorf("the server answered with an error (%d); try again", res.StatusCode)
	}
	if u, err := url.Parse(out.URL); err != nil || u.Host == "" || u.Scheme != "https" && u.Scheme != "http" {
		return "", errUnavailable
	}
	return out.URL, nil
}

var (
	errSilent      = errors.New("the server does not answer; try again")
	errUnavailable = errors.New("the server cannot ask you to sign in again")
)

// connection is the sign-in connection to use. It never guesses: with the wrong one
// the person would sign in as somebody the server does not know.
func (r ProofRequest) connection(ctx context.Context) (string, error) {
	if r.Connection != "" {
		return r.Connection, nil
	}
	client, err := authconn.New(r.Origin)
	if err != nil {
		return "", errors.New("the server's address is not valid")
	}
	list, err := client.List(ctx)
	if err != nil {
		return "", errSilent
	}
	name := ""
	for _, c := range list {
		if !c.IsOIDC() {
			continue
		}
		if name != "" {
			return "", errors.New("the server has several ways to sign in, and yours is not known here; sign out, sign in again and then sign")
		}
		name = c.Name
	}
	if name == "" {
		return "", errUnavailable
	}
	return name, nil
}

// keepsFragment refuses a sign-in whose proof would come back in the address's query,
// which the server sees. omni does that for a page on this computer that has another
// address than the server's own.
func keepsFragment(page *url.URL, begin string) error {
	server, err := url.Parse(begin)
	if err != nil {
		return errUnavailable
	}
	ip := net.ParseIP(page.Hostname())
	local := page.Hostname() == "localhost" || ip != nil && ip.IsLoopback()
	if local && (server.Host != page.Host || server.Scheme != page.Scheme) {
		return fmt.Errorf("this page has another address than the server; open it at %s://%s to sign", server.Scheme, server.Host)
	}
	return nil
}

// refusal is a code of omni's /auth/sign/ in words for the person.
func refusal(code string) error {
	switch code {
	case "SIGNING_DECLINED":
		return errors.New("the sign-in was stopped before it was finished")
	case "SIGNING_IDENTITY_MISMATCH":
		return errors.New("that was another account; sign in with the one you use here")
	case "SIGNING_NOT_FRESH":
		return errors.New("the sign-in provider did not ask you to sign in again, so it does not count; whoever runs the server can change that")
	case "SIGNING_NOT_ALLOWED":
		return errors.New("this account may not sign, or it was changed just now")
	case "SIGNING_UNAVAILABLE":
		return errUnavailable
	case "SIGNING_BAD_REQUEST":
		return errors.New("the server does not let people come back to this address after signing in; whoever runs it can change that")
	}
	return errors.New("the sign-in did not work; try again")
}
