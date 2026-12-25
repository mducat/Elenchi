/** Gives a file to save. */
export function download(content: string, type: string, name: string) {
	const a = document.createElement('a');
	a.href = URL.createObjectURL(new Blob([content], { type }));
	a.download = name;
	a.click();
	setTimeout(() => URL.revokeObjectURL(a.href), 1000);
}

/** The name of a file, from a title. */
export const slug = (s: string) =>
	s.normalize('NFKD').replace(/[^\w\s-]/g, '').trim().replace(/\s+/g, '-').toLowerCase().slice(0, 60) || 'debate';
