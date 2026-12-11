// Package field holds the reactive value cell Field[T] used by
// garnish-generated model types under <projectDir>/models/.
//
// **invariant:** Set publishes exactly once per call, after the new value
// is observable via Get; subscribers may call Get during their callback
// and will see the new value.
package field
