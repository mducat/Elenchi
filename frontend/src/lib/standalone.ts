// A component as one HTML file that opens anywhere: with the styles it uses, and no script.
import { flushSync, mount, unmount, type Component } from 'svelte';
import { i18n } from './i18n.svelte';

/** The styles of the app that something in `doc` uses. Its theme becomes the one of the reader's system. */
function styles(doc: Document, rules: CSSRuleList): string {
	// Without the states and conditions, such as :hover or :where(…): better a style too many than one missing.
	const used = (selector: string) => selector.replaceAll(':root', 'html').replace(/::?[\w-]+(\([^()]*\))?/g, '').split(',').some((one) => {
		try {
			return !!doc.querySelector(one);
		} catch {
			return false; // it was nothing but a state
		}
	});
	return [...rules].map((rule) => {
		if (rule instanceof CSSStyleRule) {
			const dark = /\[data-theme=["']?dark["']?\]/;
			if (dark.test(rule.selectorText)) {
				const light = rule.cssText.replace(dark, '');
				return used(rule.selectorText.replace(dark, '')) ? `@media (prefers-color-scheme: dark) { ${light} }` : '';
			}
			return used(rule.selectorText) ? rule.cssText : '';
		}
		if (rule instanceof CSSMediaRule) {
			const inside = styles(doc, rule.cssRules);
			return inside && `@media ${rule.conditionText} { ${inside} }`;
		}
		return '';
	}).filter(Boolean).join('\n');
}

export function standalone<P extends Record<string, unknown>>(component: Component<P>, props: P, title: string): string {
	const drawn = document.implementation.createHTMLDocument(title);
	const app = mount(component, { target: drawn.body, props });
	flushSync();
	const doc = drawn.cloneNode(true) as Document;
	unmount(app);

	const marks = doc.createTreeWalker(doc.body, NodeFilter.SHOW_COMMENT); // Svelte's own
	const comments: Node[] = [];
	while (marks.nextNode()) comments.push(marks.currentNode);
	comments.forEach((c) => c.parentNode!.removeChild(c));

	doc.documentElement.lang = i18n.locale;
	const meta = (attributes: Record<string, string>) => {
		const el = doc.createElement('meta');
		for (const [name, value] of Object.entries(attributes)) el.setAttribute(name, value);
		return el;
	};
	const style = doc.createElement('style');
	style.textContent = [...document.styleSheets].map((sheet) => styles(doc, sheet.cssRules)).join('\n');
	doc.head.prepend(meta({ charset: 'utf-8' }), meta({ name: 'viewport', content: 'width=device-width, initial-scale=1' }),
		meta({ 'http-equiv': 'Content-Security-Policy', content: "default-src 'none'; style-src 'unsafe-inline'" }));
	doc.head.append(style);
	return `<!doctype html>\n${doc.documentElement.outerHTML}\n`;
}
