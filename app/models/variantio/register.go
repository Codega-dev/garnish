package variantio

import "github.com/ricochet2200/glimmer/catalog"

// RegisterAll registers each variant into glimmer's catalog so the designer
// resolves them by name. It uses the non-panicking TryRegisterVariant and
// returns the errors of any entries it skipped, so a stale or malformed
// persisted variant degrades gracefully instead of crashing project open. The
// good entries still register.
//
// The designer calls this on project open (after the built-in widgets and their
// premade variants have registered); a built app registers via the generated
// file's own init(), where a malformed literal would instead be a compile error.
func RegisterAll(variants []catalog.Variant) []error {
	var errs []error
	for _, v := range variants {
		if err := catalog.TryRegisterVariant(v); err != nil {
			errs = append(errs, err)
		}
	}
	return errs
}
