package update

import "context"

// prepare downloads and verifies everything and returns the path of the staged
// binary. Nothing outside the private stage directory changes here. The order
// is the one of scripts/install.sh: the signature of checksums.txt, the
// SHA-256 of the archive, the attestation of the archive. checks is filled as
// each check passes.
func (u Updater) prepare(ctx context.Context, st *stage, plan Plan, skipAttestation bool, checks *Checks) (string, error) {
	sums, err := u.fetchChecksums(ctx, st, plan)
	if err != nil {
		return "", err
	}
	checks.Signature = true
	if err := u.fetchArchive(ctx, st, plan, sums, u.Cfg.Limits.ArchiveBytes); err != nil {
		return "", err
	}
	checks.Checksum = true
	if checks.Attestation, checks.Reason, err = u.attest(ctx, st.path(plan.Archive.Name), skipAttestation); err != nil {
		return "", err
	}
	x, err := NewExtractor(plan.Format, plan.BinaryName, ExtractLimits{
		BinaryBytes: u.Cfg.Limits.BinaryBytes, Entries: u.Cfg.Limits.ArchiveEntries,
	})
	if err != nil {
		return "", err
	}
	staged, err := st.extract(x, plan.Archive.Name, plan.BinaryName)
	if err != nil {
		return "", err
	}
	return staged, u.Version.Check(ctx, staged, plan.Release.Version)
}

// fetchChecksums downloads checksums.txt and its cosign bundle, proves where
// the file came from and only then parses it.
func (u Updater) fetchChecksums(ctx context.Context, st *stage, plan Plan) (Checksums, error) {
	if _, err := st.download(ctx, plan.Checksums, u.Cfg.Limits.ChecksumsBytes); err != nil {
		return nil, err
	}
	if _, err := st.download(ctx, plan.Bundle, u.Cfg.Limits.ChecksumsBytes); err != nil {
		return nil, err
	}
	file := st.path(plan.Checksums.Name)
	if err := u.Signature.VerifySignature(ctx, file, st.path(plan.Bundle.Name)); err != nil {
		return nil, err
	}
	data, err := readCapped(u.FS, file, u.Cfg.Limits.ChecksumsBytes)
	if err != nil {
		return nil, err
	}
	return ParseChecksums(data)
}

// fetchArchive downloads the archive and compares its SHA-256 with the
// authenticated checksums file.
func (u Updater) fetchArchive(ctx context.Context, st *stage, plan Plan, sums Checksums, limit int64) error {
	want, ok := sums.Lookup(plan.Archive.Name)
	if !ok {
		return newErr(ErrChecksumMissing, "error.checksum_missing", "name", plan.Archive.Name)
	}
	got, err := st.download(ctx, plan.Archive, limit)
	if err != nil {
		return err
	}
	if got != want {
		return newErr(ErrChecksumMismatch, "error.checksum_mismatch", "name", plan.Archive.Name)
	}
	return nil
}
