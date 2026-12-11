// Package ops defines typed GraphQL operations — one struct per query or
// mutation — for garnish's data-bearing pages. Each Op implements
// gql.Operation: GraphQL() returns the document, Vars() returns the variable
// map. Pages call gql.Run[ResultType](ctx, client, op) to dispatch.
//
// **invariant:** none — see individual exported symbols.
package ops
