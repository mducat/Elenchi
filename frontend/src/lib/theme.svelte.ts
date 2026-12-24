// Light or dark. Follows the system until someone picks with the header button; the choice
// is kept in this browser. app.html sets data-theme before the first paint, app.css holds
// both sets of colours, and canvas views redraw when `theme.dark` changes.
const KEY = 'elenchi.theme';
const system = typeof matchMedia === 'undefined' ? null : matchMedia('(prefers-color-scheme: dark)');

function chosen(): string | null {
	try {
		return localStorage.getItem(KEY);
	} catch {
		return null;
	}
}

export const theme = $state({ dark: typeof document !== 'undefined' && document.documentElement.dataset.theme === 'dark' });

function apply(dark: boolean) {
	document.documentElement.dataset.theme = dark ? 'dark' : 'light'; // before the state: canvas views read the colours
	theme.dark = dark;
}

export function toggleTheme() {
	apply(!theme.dark);
	try {
		localStorage.setItem(KEY, theme.dark ? 'dark' : 'light');
	} catch {
		/* storage unavailable: until the page is reloaded */
	}
}

system?.addEventListener('change', (e) => {
	if (!chosen()) apply(e.matches);
});
