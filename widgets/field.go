package widgets

import "example.com/garnish/field"

// Field is a generic alias for field.Field[T]. It exists because generated
// model files import widgets.Field through modelemit.WidgetsImportPath;
// switching the emitter to the new path (plus a migration for projects
// already on disk) is a separate change. The alias is the same type, so no
// caller changes.
type Field[T any] = field.Field[T]
