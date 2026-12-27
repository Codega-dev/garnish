package serverproject

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"

	"example.com/garnish/app/atomicfile"
	"example.com/garnish/app/projectsync"
	"example.com/garnish/app/server/gql"
	"example.com/garnish/app/viewer"
)

// Who is the id of the person with that token. ask asks the server (viewer.ID); its
// answer is remembered in file, with a hash of the token, for when the server cannot be
// reached. It blocks.
//
// **On error:** projectsync.ErrSignedOut: the server does not take the token. ErrOffline:
// it did not answer, and has not been asked before.
func Who(ctx context.Context, file, token string, ask func(context.Context) (string, error)) (string, error) {
	var known struct{ Token, ID string }
	sum := sha256.Sum256([]byte("viewer " + token))
	hash := hex.EncodeToString(sum[:])
	id, err := ask(ctx)
	var rejected gql.AuthError
	if errors.Is(err, viewer.ErrNoViewer) || errors.As(err, &rejected) {
		return "", &projectsync.RemoteError{Op: "viewer", Kind: projectsync.ErrSignedOut}
	}
	if err != nil {
		if b, rerr := os.ReadFile(file); rerr == nil && json.Unmarshal(b, &known) == nil && known.Token == hash && known.ID != "" {
			return known.ID, nil
		}
		return "", &projectsync.RemoteError{Op: "viewer", Kind: projectsync.ErrOffline, Message: err.Error()}
	}
	known.Token, known.ID = hash, id
	if b, err := json.Marshal(known); err == nil && os.MkdirAll(filepath.Dir(file), 0o755) == nil {
		_ = atomicfile.Write(file, b, 0o600) // without it the next start needs the server
	}
	return id, nil
}
