// Package gql defines the typed GraphQL operation layer for garnish: the
// Operation and Validator interfaces, the generic Run runner, and the Client
// transport wrapper.
//
// Pages issue mutations and one-shot queries through Run[Res] — a single call
// that validates, dispatches, and decodes into a typed result. List queries
// that drive Tree/Table widgets remain in gqlsource, which is better suited
// for pagination and live subscriptions.
//
// **invariant:** none — see individual exported symbols.
package gql
