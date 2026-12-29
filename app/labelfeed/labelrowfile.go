package labelfeed

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
)

// Frozen misfit training rows, attached to label tickets as file objects.
//
// A misfit ticket carries the disagreement in columns so queues stay
// queryable; the training row it will become lives beside it as a file
// object, written at filing time (by training misfit-sync) and re-written
// (never mutated) here on relabel. Pre-training export is then query →
// download → concatenate: no field translation, so export cannot drift
// from what was adjudicated.
//
// The filename IS the join key (sha256 of the exact bytes, stored as
// data.row_file): recomputed, never stored as an id. A file that already
// exists is reused.
//
// Field order below mirrors mci's misfitRow field-for-field (same names,
// same order) so both writers hash identical content identically — keep
// the two in sync; the roundtrip test pins this file's bytes.
type labelRowFile struct {
	TaskID      string            `json:"task_id"`
	Family      string            `json:"family"`
	Stratum     string            `json:"stratum"`
	Domain      string            `json:"domain"`
	Teacher     string            `json:"teacher"`
	Model       string            `json:"model"`
	Gate        labelRowFileGate  `json:"gate"`
	Kept        bool              `json:"kept"`
	Messages    []labelRowFileMsg `json:"messages"`
	StoredLabel string            `json:"stored_label"`
	ModelPred   string            `json:"model_pred"`
	Label       string            `json:"label"`
	Confidence  float64           `json:"confidence"`
	Kind        string            `json:"kind"`
	Source      string            `json:"source"`
	Set         string            `json:"set"`
}

type labelRowFileGate struct {
	Verdict  string `json:"verdict"`
	Verified bool   `json:"verified"`
}

type labelRowFileMsg struct {
	Role    string `json:"role"`
	Content string `json:"content"`
}

// rowFileBytes renders the frozen row for an adjudicated label: label is
// the decided class name, verified marks human judgment. Set names the
// training set the row belongs to (the ticket's TrainingSet); model is the
// scorer. Deterministic.
func rowFileBytes(l Label, set, model, label string, verified bool) ([]byte, error) {
	stratum := l.Stratum
	if stratum == "" {
		stratum = "(none)"
	}
	row := labelRowFile{
		TaskID:      rowDedupKey(set, model, l.Premise, l.Hypothesis),
		Family:      l.Family,
		Stratum:     stratum,
		Domain:      l.Domain,
		Teacher:     model,
		Model:       model,
		Gate:        labelRowFileGate{Verdict: label, Verified: verified},
		Kept:        true,
		StoredLabel: l.Stored,
		ModelPred:   l.Model,
		Label:       label,
		Confidence:  l.Confidence,
		Kind:        l.PairKind,
		Source:      l.Source,
		Set:         set,
	}
	if row.Family == "" {
		row.Family = "claim-compare"
	}
	row.Messages = []labelRowFileMsg{
		{Role: "user", Content: "PREMISE:\n" + l.Premise + "\n\nHYPOTHESIS:\n" + l.Hypothesis},
		{Role: "assistant", Content: fmt.Sprintf(`{"verdict": %q}`, label)},
	}
	return json.Marshal(row)
}

// rowDedupKey identifies one disagreement across runs: pair text plus set
// plus model (mirrors mci's misfitDedupKey domain separation so filenames
// agree across writers).
func rowDedupKey(set, model, premise, hypothesis string) string {
	sum := sha256.Sum256([]byte("misfit\x00" + set + "\x00" + model + "\x00" + premise + "\x00" + hypothesis))
	return hex.EncodeToString(sum[:])
}

// rowFilename names a row file by content hash.
func rowFilename(body []byte) string {
	sum := sha256.Sum256(body)
	return "misfit-row-" + hex.EncodeToString(sum[:])[:16] + ".json"
}

// fileDocs are the minimal file-object documents (mirroring garnish's
// uploads_fs.go reference implementation): lookup by name, presigned
// upload, confirm, presigned download.
const rowFileByNameDoc = `query($fn:String!){ files(filter:{filename:{_eq:$fn}}){ id } }`

const rowFileRequestUploadDoc = `mutation($input: RequestUploadFilesInput!) {
  requestUploadFiles(input: $input) {
    id presignedURL method headers { name value } formParams { name value }
  }
}`

const rowFileConfirmDoc = `mutation($id: ID!) { confirmUploadFiles(id: $id) { id } }`

const rowFileDownloadDoc = `query($id: ID!) { filesDownloadURL(id: $id) }`

// ensureRowFile returns the file id for row bytes, uploading only when no
// file with this content hash exists.
func (f Feed) ensureRowFile(ctx context.Context, filename string, body []byte) (string, error) {
	if f.C == nil {
		return "", fmt.Errorf("no ticket store is configured, so a row file cannot be stored")
	}
	var found struct {
		Files []struct {
			ID string `json:"id"`
		} `json:"files"`
	}
	if err := do(ctx, f.C, rowFileByNameDoc, map[string]any{"fn": filename}, &found); err != nil {
		return "", fmt.Errorf("looking up row file %s: %w", filename, err)
	}
	if len(found.Files) > 0 {
		return found.Files[0].ID, nil
	}
	var up struct {
		RequestUploadFiles struct {
			ID           string `json:"id"`
			PresignedURL string `json:"presignedURL"`
			Method       string `json:"method"`
			Headers      []struct {
				Name  string `json:"name"`
				Value string `json:"value"`
			} `json:"headers"`
		} `json:"requestUploadFiles"`
	}
	if err := do(ctx, f.C, rowFileRequestUploadDoc, map[string]any{"input": map[string]any{
		"filename": filename, "mimeType": "application/json", "sizeBytes": len(body),
	}}, &up); err != nil {
		return "", fmt.Errorf("requesting upload for %s: %w", filename, err)
	}
	method := up.RequestUploadFiles.Method
	if method == "" {
		method = http.MethodPut
	}
	req, err := http.NewRequestWithContext(ctx, method, up.RequestUploadFiles.PresignedURL, bytes.NewReader(body))
	if err != nil {
		return "", fmt.Errorf("building upload for %s: %w", filename, err)
	}
	req.Header.Set("Content-Type", "application/json")
	for _, h := range up.RequestUploadFiles.Headers {
		req.Header.Set(h.Name, h.Value)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("uploading %s: %w", filename, err)
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 1<<20))
	if res.StatusCode/100 != 2 {
		return "", fmt.Errorf("uploading %s: HTTP %d", filename, res.StatusCode)
	}
	var conf struct {
		ConfirmUploadFiles struct {
			ID string `json:"id"`
		} `json:"confirmUploadFiles"`
	}
	if err := do(ctx, f.C, rowFileConfirmDoc, map[string]any{"id": up.RequestUploadFiles.ID}, &conf); err != nil {
		return "", fmt.Errorf("confirming upload %s: %w", filename, err)
	}
	return conf.ConfirmUploadFiles.ID, nil
}
