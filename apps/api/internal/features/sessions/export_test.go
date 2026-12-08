package sessions

// UntouchedPredicate exposes the predicate to the external integration
// tests, which cannot live in this package: testutil imports it.
const UntouchedPredicate = untouchedPredicate
