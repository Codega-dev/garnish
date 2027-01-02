package wikifake

import (
	"encoding/json"
	"fmt"
	"maps"
	"path"
	"slices"
	"strings"
)

// Data files are kept in Pages beside the pages.

// isData reports whether p is a data file.
func isData(p string) bool {
	return slices.Contains([]string{".json", ".yaml", ".yml", ".csv", ".txt"}, strings.ToLower(path.Ext(p)))
}

// isAttachment reports whether p is a file that is only downloaded.
func isAttachment(p string) bool {
	return slices.Contains([]string{".pdf", ".png", ".mp4"}, strings.ToLower(path.Ext(p)))
}

func dataFiles(branch map[string]string) []string {
	return slices.DeleteFunc(slices.Sorted(maps.Keys(branch)), func(p string) bool { return !isData(p) })
}

// dataID stands between the draft and the path in the id of a data file behind a link.
const dataID = ":data:"

// readData is wiki.data.read.
func (s *Server) readData(draft string, branch map[string]string, req map[string]any) any {
	p := str(req, "path")
	if href := str(req, "link"); href != "" {
		if at := path.Join(path.Dir(str(req, "from")), href); strings.HasPrefix(href, "/") {
			p = strings.TrimPrefix(href, "/")
		} else {
			p = at
		}
		if _, ok := branch[p]; !ok || !isAttachment(p) {
			p = s.target(branch, str(req, "from"), href)
		}
		if p == "" {
			return refusal{"NOT_FOUND", "wiki: no page or file at " + href}
		}
	}
	if !isData(p) && !isAttachment(p) {
		return refusal{"HANDLER_ERROR", fmt.Sprintf("wiki: %q is not a data file", p)}
	}
	if _, ok := branch[p]; !ok {
		return map[string]any{"path": p, "missing": true}
	}
	return map[string]any{"path": p, "name": path.Base(p), "file_id": "f", "url": s.link("get", draft+dataID+p), "expires_at": s.linkEnd()}
}

// jsonFindings is the plugin's check of a .json file.
func jsonFindings(p, src string) []map[string]any {
	var v json.RawMessage
	if !strings.EqualFold(path.Ext(p), ".json") || strings.TrimSpace(src) == "" {
		return nil
	}
	err := json.Unmarshal([]byte(src), &v)
	if err == nil {
		return nil
	}
	line := 1
	if at, ok := err.(*json.SyntaxError); ok { //nolint:errorlint // Unmarshal's own
		line += strings.Count(src[:max(at.Offset-1, 0)], "\n")
	}
	return []map[string]any{{"severity": "error", "message": fmt.Sprintf("Invalid JSON: line %d: %v", line, err), "code": "invalid_json", "line": line,
		"anchor": map[string]any{"kind": "file"}, "fixes": nil, "new": true}}
}
