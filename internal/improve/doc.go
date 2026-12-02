// Package improve builds an anonymised feedback report about one rule: a false
// alarm that people approve often, or a command that ran but looks dangerous.
//
// The report holds a rule id, a verdict, a generalised command shape with every
// path, host, user name and project name removed, a count, the Zaslon version
// and the operating system. It renders as Markdown and as a prefilled URL of
// the GitHub issue form. Nothing here sends anything: a person looks at the
// preview and decides whether to open the URL.
package improve
