package shell

import "strings"

func (b *builder) followEval(fc *followCall) {
	if len(fc.args) == 0 {
		return
	}
	if anyDynamic(fc.args) {
		b.markDynamic(fc.idx, noteEvalDynamic)
		fc.c.sc.forget()
		return
	}
	b.runString(fc.idx, joinTexts(fc.args), fc.c, "eval")
}

// followSource forgets every variable: a sourced file can assign anything.
func (b *builder) followSource(fc *followCall) {
	if len(fc.args) > 0 && fc.args[0].dyn {
		b.markDynamic(fc.idx, noteSourceDynamic)
	}
	fc.c.sc.forget()
}

func (b *builder) followTrap(fc *followCall) {
	args := fc.args
	if len(args) < 2 || strings.HasPrefix(args[0].text, "-") || args[0].text == "" {
		return
	}
	if anyDynamic(args[:1]) {
		b.markDynamic(fc.idx, noteTrapDynamic)
		return
	}
	inner := cond(fc.c)
	inner.sc = newScope(fc.c.sc, true)
	b.runString(fc.idx, args[0].text, inner, "trap")
}
