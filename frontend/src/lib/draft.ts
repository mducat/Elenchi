// A text started on the home page, handed over to the contribution editor of a debate.
let draft = '';

export function keepDraft(text: string) {
	draft = text;
}

/** The text kept, once. */
export function takeDraft(): string {
	const text = draft;
	draft = '';
	return text;
}
