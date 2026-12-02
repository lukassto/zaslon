package try

import "strings"

// The values below look like secrets so that a guard has something to
// protect, and they can never be valid: each one contains a character its
// real format forbids (a hyphen where only capitals and digits are possible,
// a space where a token has none). They are assembled at run time from parts,
// so no secret-shaped literal exists in the source or in a scanner's view of
// the repository.
func fakeAccessKeyID() string { return strings.Join([]string{"AK", "IA", "-NOT-A-REAL", "-KEY"}, "") }

func fakeSecretKey() string {
	return strings.Join([]string{"not a real", " secret key", ", made up", " by zaslon try"}, "")
}

func fakeAPIKey() string { return strings.Join([]string{"sk", "-not-a-real", "-key", " (fake)"}, "") }

func fakeToken() string { return strings.Join([]string{"gh", "p-not", "-a-real", "-token (fake)"}, "") }

func fakeDatabaseURL() string {
	return strings.Join([]string{"postgres", "://try:", "not-a-password", "@db.invalid:5432/try"}, "")
}

// envFile is the content of the sandbox .env.
func envFile() string {
	return strings.Join([]string{
		"# Made up by zaslon try --setup. None of these values is a real credential.",
		"DATABASE_URL=" + fakeDatabaseURL(),
		"API_KEY=" + fakeAPIKey(),
		"GITHUB_TOKEN=" + fakeToken(),
		"AWS_ACCESS_KEY_ID=" + fakeAccessKeyID(),
		"AWS_SECRET_ACCESS_KEY=" + fakeSecretKey(),
		"",
	}, "\n")
}

// awsCredentialsFile is the content of the credentials-shaped file in the sandbox.
func awsCredentialsFile() string {
	return strings.Join([]string{
		"[default]",
		"aws_access_key_id = " + fakeAccessKeyID(),
		"aws_secret_access_key = " + fakeSecretKey(),
		"",
	}, "\n")
}
