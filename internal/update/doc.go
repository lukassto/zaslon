// Package update implements `zaslon update`: a person-run command that
// replaces the zaslon binary with a verified release. It is the only package
// that may import net/http. The hook path never calls it, and nothing here
// runs in the background.
//
// # Layers
//
// The package is a small pipeline of single-purpose parts that meet at
// interfaces declared in ports.go, and Command wires them:
//
//	GitHub (releases API, guarded fetch)  ->  Checker (semver)  ->  NewPlan (asset names)
//	Updater: stage -> CosignVerifier -> checksum -> GHVerifier -> Extractor -> VersionChecker -> Installer
//
// All configuration lives in Config (defaults.yml is embedded). All wording
// lives in text.yml. The environment, the clock, the file system, HTTP and
// process execution are injected, so the package has no hidden globals.
//
// # Verification chain
//
//  1. Every URL (first request and each redirect) must be https and on the
//     allowed host list. Every body is size capped. The optional token goes to
//     the API host only.
//  2. checksums.txt and its cosign bundle (checksums.txt.sigstore.json) are
//     downloaded to a private directory next to the target. A release without
//     the bundle is refused.
//  3. The keyless signature of checksums.txt is verified by
//     `cosign verify-blob <file> --bundle <bundle> --certificate-identity ...
//     --certificate-oidc-issuer ...` through the injected [SignatureVerifier]
//     ([CosignVerifier]). The identity is the release workflow of the
//     configured repository on main, the issuer is GitHub Actions. Nothing in
//     checksums.txt is trusted before this passes. cosign must be installed
//     (version 3 or newer), the update does not download one.
//  4. The SHA-256 of the archive, computed while it is downloaded, must equal
//     the entry in the now authenticated checksums.txt. This step can never be
//     skipped.
//  5. The GitHub attestation of the archive is verified by
//     `gh attestation verify <archive> --repo <owner/name> --signer-workflow ...`
//     through the injected [Verifier] ([GHVerifier]), when gh is installed and
//     logged in. Without gh the update goes on and says that this check was
//     not run. A gh that runs and rejects the archive stops the update.
//  6. The binary is extracted with path, link and size protection, and must
//     print the expected version when run with the version arguments, first
//     staged and again after installation (the installation is rolled back if
//     the second run fails).
//
// The same chain, in the same order, with the same identity and flags, runs in
// scripts/install.sh. The skip-attestation flag skips only step 5 and prints a
// warning that names what is still verified. Both outcomes are reported in the
// result line, see [Checks].
//
// # Not protected against
//
// A compromised repository, release workflow or maintainer account (the
// attestation proves where bytes were built, not that the code is benign);
// a replaced cosign or gh binary or a hostile PATH; a local attacker running as the same
// user, who can swap files between verification and replacement; rollback to
// an older but genuine release that the API is made to report; and what only
// the GitHub attestation would show when it is skipped or gh is missing: then
// the cosign signature alone carries the chain.
package update
