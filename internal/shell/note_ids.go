package shell

// noteID is the stable id of an entry of the notes catalogue (data/notes.yml).
// The code only ever names ids, the text lives in the catalogue.
type noteID string

const (
	noteInputTooLarge      noteID = "input_too_large"
	noteObscuring          noteID = "obscuring_characters"
	noteSyntaxError        noteID = "syntax_error"
	noteCommandWordOddity  noteID = "command_word_oddity"
	noteInternalError      noteID = "internal_error"
	noteStringDepth        noteID = "string_depth"
	noteStringBudget       noteID = "string_budget"
	noteNestedSyntaxError  noteID = "nested_syntax_error"
	noteWrapperChain       noteID = "wrapper_chain"
	noteCommandWordDynamic noteID = "command_word_dynamic"
	noteCommandWordEmpty   noteID = "command_word_empty"
	noteIFSAssigned        noteID = "ifs_assigned"
	noteIFSUsed            noteID = "ifs_used"
	noteRunStringDepth     noteID = "run_string_depth"
	noteSourceDynamic      noteID = "source_dynamic"
	noteSubscriptBuiltin   noteID = "subscript_builtin"
	noteTestSubscript      noteID = "test_subscript"
	noteEnvSplit           noteID = "wrapper_env_split"
	noteShellOperand       noteID = "shell_operand_dynamic"
	noteShellC             noteID = "shell_c_dynamic"
	noteShellStdin         noteID = "shell_stdin_dynamic"
	noteEvalDynamic        noteID = "eval_dynamic"
	noteTrapDynamic        noteID = "trap_dynamic"
	noteSSHDynamic         noteID = "ssh_dynamic"
	noteWatchDynamic       noteID = "watch_dynamic"
	noteSuDynamic          noteID = "su_dynamic"
	noteInterpreter        noteID = "interpreter_dynamic"
	noteOptionDynamic      noteID = "option_exec_dynamic"
	noteSedScript          noteID = "sed_script_unreadable"
	noteTreeDepth          noteID = "tree_depth"
	noteUnsupported        noteID = "unsupported_construct"
	noteTooManyCommands    noteID = "too_many_commands"
	noteWorkBudget         noteID = "work_budget"
	noteBraceExpansion     noteID = "brace_expansion"
	noteTooManyFields      noteID = "too_many_fields"
	noteTooManyParts       noteID = "too_many_parts"
	noteValueTooLong       noteID = "value_too_long"
	noteWindowsDynamic     noteID = "windows_dynamic"
	noteWindowsOption      noteID = "windows_option"
	noteWindowsEncoded     noteID = "windows_encoded"
	noteWindowsConstruct   noteID = "windows_construct"
	noteRedirectDynamic    noteID = "redirect_dynamic"
)

// requiredNotes lists every id the code can ask for. Loading fails when the
// catalogue lacks one, or has an id that is not in this list.
func requiredNotes() []noteID {
	return []noteID{
		noteInputTooLarge, noteObscuring, noteSyntaxError, noteCommandWordOddity, noteInternalError,
		noteStringDepth, noteStringBudget, noteNestedSyntaxError, noteWrapperChain, noteCommandWordDynamic,
		noteCommandWordEmpty, noteIFSAssigned, noteIFSUsed, noteRunStringDepth, noteSourceDynamic,
		noteSubscriptBuiltin, noteTestSubscript, noteEnvSplit, noteShellOperand, noteShellC, noteShellStdin,
		noteEvalDynamic, noteTrapDynamic, noteSSHDynamic, noteWatchDynamic, noteSuDynamic, noteInterpreter, noteOptionDynamic, noteSedScript,
		noteTreeDepth, noteUnsupported, noteTooManyCommands, noteWorkBudget, noteBraceExpansion,
		noteTooManyFields, noteTooManyParts, noteValueTooLong,
		noteWindowsDynamic, noteWindowsOption, noteWindowsEncoded, noteWindowsConstruct,
		noteRedirectDynamic,
	}
}
