// Package ctxfacts answers questions about the context a command runs in: the
// git branch, uncommitted changes, an SSH session, root, the kube context and
// the cloud profile. The policy engine asks for a fact only when a rule needs
// it, under a time limit, and treats a fact that could not be found as unknown.
//
// Trust: the environment variables read here (SSH_CONNECTION, AWS_PROFILE and
// so on) come from the hook process, which the host starts. They are host
// facts, not ZASLON_* settings. An agent that can set variables for the host
// itself has already left the model this guard assumes.
package ctxfacts
