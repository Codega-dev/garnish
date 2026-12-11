package gql

// ValidationError wraps the error returned by a Validator.Validate() call.
// It is returned by Run before any network I/O is attempted.
type ValidationError struct{ Cause error }

func (e *ValidationError) Error() string { return "validation: " + e.Cause.Error() }
func (e *ValidationError) Unwrap() error { return e.Cause }

// TransportError wraps a network, encoding, or decode failure that occurs
// below the GraphQL protocol layer.
type TransportError struct{ Cause error }

func (e *TransportError) Error() string { return "transport: " + e.Cause.Error() }
func (e *TransportError) Unwrap() error { return e.Cause }

// GraphQLError is returned when the server's "errors" array is non-empty.
// Message is the first server-supplied error message.
type GraphQLError struct{ Message string }

func (e *GraphQLError) Error() string { return "graphql: " + e.Message }

// AuthError is returned by Client.Execute when the server responds with
// HTTP 401. Callers type-check for it to trigger re-authentication.
type AuthError string

func (e AuthError) Error() string { return "gql: auth: " + string(e) }
