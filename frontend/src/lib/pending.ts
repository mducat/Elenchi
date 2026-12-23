// Feedback for buttons that start a request, without wiring each handler.
//
// A capture listener remembers which button (or form submitter) the user just activated.
// api.request() reports every request it starts; a request started while that
// interaction is being handled — or while the same button is already busy, which covers
// handlers chaining several requests (create a statement, then the objection, then
// reload) — is attributed to the button. While it has requests in flight the button gets
// data-busy / aria-busy (spinner and "busy" for screen readers, see app.css) and further
// activations are swallowed, so a slow request cannot be submitted twice.

type Owner = { el: HTMLElement; inFlight: number; release?: ReturnType<typeof setTimeout> };

const owners = new Map<HTMLElement, Owner>();
let trigger: HTMLElement | null = null;
let triggerTimer: ReturnType<typeof setTimeout> | undefined;
/** The most recent owner, kept for a short grace period to catch chained requests. */
let lastOwner: Owner | null = null;
const GRACE_MS = 150;

function busyButton(el: Element | null): HTMLElement | null {
	const b = el?.closest?.('button, [role="button"], input[type="submit"]') as HTMLElement | null;
	return b && !b.closest('[data-no-busy]') ? b : null;
}

function remember(el: HTMLElement | null) {
	trigger = el;
	clearTimeout(triggerTimer);
	// The handler's synchronous part — where requests start — runs within this task.
	triggerTimer = setTimeout(() => (trigger = null), 0);
}

let installed = false;
/** Call once (the root layout does). */
export function installPendingFeedback() {
	if (installed || typeof document === 'undefined') return;
	installed = true;
	document.addEventListener(
		'click',
		(e) => {
			const b = busyButton(e.target as Element);
			if (b?.dataset.busy) {
				// Already working on it: ignore repeated activations.
				e.preventDefault();
				e.stopImmediatePropagation();
				return;
			}
			remember(b);
		},
		true
	);
	document.addEventListener(
		'submit',
		(e) => {
			const se = e as SubmitEvent;
			const b = (se.submitter as HTMLElement | null) ?? (e.target as HTMLFormElement).querySelector<HTMLElement>('[type="submit"], button:not([type])');
			if (b?.dataset.busy) {
				e.preventDefault();
				e.stopImmediatePropagation();
				return;
			}
			remember(b);
		},
		true
	);
}

function mark(o: Owner) {
	clearTimeout(o.release);
	o.el.dataset.busy = 'true';
	o.el.setAttribute('aria-busy', 'true');
}

function unmark(o: Owner) {
	delete o.el.dataset.busy;
	o.el.removeAttribute('aria-busy');
	owners.delete(o.el);
	if (lastOwner === o) lastOwner = null;
}

/** Called by api.request for every request; returns the promise unchanged. */
export function track<T>(p: Promise<T>): Promise<T> {
	let owner: Owner | null = null;
	if (trigger && trigger.isConnected) {
		owner = owners.get(trigger) ?? { el: trigger, inFlight: 0 };
		owners.set(trigger, owner);
	} else if (lastOwner && lastOwner.el.isConnected && lastOwner.el.dataset.busy) {
		owner = lastOwner; // a follow-up request of the same action
	}
	if (!owner) return p;
	const o = owner;
	lastOwner = o;
	o.inFlight++;
	mark(o);
	const done = () => {
		o.inFlight--;
		if (o.inFlight > 0) return;
		// Stay busy a moment: the handler may start its next request right after this one.
		o.release = setTimeout(() => o.inFlight === 0 && unmark(o), GRACE_MS);
	};
	p.then(done, done);
	return p;
}
