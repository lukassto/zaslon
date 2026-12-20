package update

import "context"

// prepare downloads and verifies everything and returns the path of the staged
// binary. Nothing outside the private stage directory changes here. All
// downloads come first, so a person sees one progress bar, but nothing that was
// downloaded is trusted or read before its check: checksums.txt is parsed only
// after the signature held, and the archive is unpacked only after its SHA-256
// matched the signed list and the attestation held. The checks run in the
// order of scripts/install.sh: the signature of checksums.txt, the SHA-256 of
// the archive, the attestation of the archive. checks is filled as each check
// passes.
func (u Updater) prepare(ctx context.Context, st *stage, plan Plan, skipAttestation bool, checks *Checks) (string, error) {
	got, err := u.download(ctx, st, plan)
	if err != nil {
		return "", err
	}
	sums, err := u.verifyChecksums(ctx, st, plan)
	if err != nil {
		return "", err
	}
	checks.Signature = true
	u.report(Step{Kind: StepSignature})
	if err := u.compareArchive(plan, sums, got); err != nil {
		return "", err
	}
	checks.Checksum = true
	u.report(Step{Kind: StepChecksum})
	if checks.Attestation, checks.Reason, err = u.attest(ctx, st.path(plan.Archive.Name), skipAttestation); err != nil {
		return "", err
	}
	u.reportAttestation(*checks)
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

// download fetches checksums.txt, its cosign bundle and the archive into the
// stage. It returns the SHA-256 of the archive as it was written.
func (u Updater) download(ctx context.Context, st *stage, plan Plan) (string, error) {
	start := u.Clock.Now()
	if err := u.downloadSigned(ctx, st, plan); err != nil {
		return "", err
	}
	pw := &progressWriter{total: plan.Archive.Size, report: u.rep}
	got, err := st.download(ctx, plan.Archive, u.Cfg.Limits.ArchiveBytes, pw)
	if err != nil {
		return "", err
	}
	u.report(Step{Kind: StepDownload, Size: pw.done, Elapsed: u.Clock.Now().Sub(start)})
	return got, nil
}

// downloadSigned fetches checksums.txt and its cosign bundle.
func (u Updater) downloadSigned(ctx context.Context, st *stage, plan Plan) error {
	if _, err := st.download(ctx, plan.Checksums, u.Cfg.Limits.ChecksumsBytes, nil); err != nil {
		return err
	}
	_, err := st.download(ctx, plan.Bundle, u.Cfg.Limits.ChecksumsBytes, nil)
	return err
}

// fetchChecksums downloads checksums.txt and its bundle and verifies them. The
// rules update uses it before it downloads its bundle.
func (u Updater) fetchChecksums(ctx context.Context, st *stage, plan Plan) (Checksums, error) {
	if err := u.downloadSigned(ctx, st, plan); err != nil {
		return nil, err
	}
	return u.verifyChecksums(ctx, st, plan)
}

// fetchArchive downloads the archive and compares its SHA-256 with the
// authenticated checksums, up to limit bytes.
func (u Updater) fetchArchive(ctx context.Context, st *stage, plan Plan, sums Checksums, limit int64) error {
	got, err := st.download(ctx, plan.Archive, limit, nil)
	if err != nil {
		return err
	}
	return u.compareArchive(plan, sums, got)
}

// verifyChecksums proves where checksums.txt came from and only then parses it.
func (u Updater) verifyChecksums(ctx context.Context, st *stage, plan Plan) (Checksums, error) {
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

// compareArchive compares the SHA-256 of the archive with the authenticated
// checksums file.
func (u Updater) compareArchive(plan Plan, sums Checksums, got string) error {
	want, ok := sums.Lookup(plan.Archive.Name)
	if !ok {
		return newErr(ErrChecksumMissing, "error.checksum_missing", "name", plan.Archive.Name)
	}
	if got != want {
		return newErr(ErrChecksumMismatch, "error.checksum_mismatch", "name", plan.Archive.Name)
	}
	return nil
}

// progressWriter counts the bytes of the archive and tells the reporter.
type progressWriter struct {
	done, total int64
	report      Reporter
}

func (p *progressWriter) Write(b []byte) (int, error) {
	p.done += int64(len(b))
	if p.report != nil {
		p.report.Progress(p.done, p.total)
	}
	return len(b), nil
}

// report passes the end of a step on when someone listens.
func (u Updater) report(s Step) {
	if u.rep != nil {
		u.rep.Step(s)
	}
}

// reportAttestation tells how the attestation ended: checked, or not checked
// and why. Not checked is a note, never a failure, see attest.
func (u Updater) reportAttestation(k Checks) {
	if k.Attestation == attestationVerified {
		u.report(Step{Kind: StepAttestation})
		return
	}
	u.report(Step{Kind: StepAttestation, Status: StepWarn, Reason: k.Reason})
}
