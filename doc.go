// Package buildsmokerunner is a small, dependency-free Go library: Windows smoke runner that starts a copied game build from a long path with spaces, follows log markers per step, takes a screenshot, closes it and reports the result
//
// The public API is every exported identifier of this root package. Functions are pure: they do
// no I/O, keep no global mutable state and report invalid input through returned errors.
package buildsmokerunner
