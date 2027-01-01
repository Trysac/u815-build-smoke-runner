// Package buildsmokerunner smoke-tests a shipped game build on Windows.
//
// [RunSmoke] copies the folder of an executable to a temporary folder whose path
// contains "long path with spaces", starts the copy with its data redirected to a
// new folder, follows log markers step by step against the time limits of a plan,
// takes a screenshot, closes the whole process tree and returns a tool-report.v1
// [Report]. [BuildManifest] describes a build folder as a build-manifest.v1
// document. [ValidateToolReport] and [ValidateBuildManifest] check documents
// against the embedded schemas. [Run] and [Main] implement the smoke command.
package buildsmokerunner
