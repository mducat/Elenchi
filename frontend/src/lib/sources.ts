import { t } from './i18n.svelte';
import type { SourceCitation } from './types';

/** Whether a text is a DOI, as the server reads it: alone, after "doi:" or as an address of doi.org. */
export const isDoi = (s: string) => /^(?:doi:\s*|https?:\/\/(?:www\.|dx\.)?doi\.org\/)?10\.\d{4,9}(?:\.\d+)*\/\S+$/i.test(s.trim());

/** The address of a source. No browser opens the old "doi:" ones. */
export const sourceHref = (uri: string) => uri.replace(/^doi:\s*/i, 'https://doi.org/');

/** Who wrote it, where and when. */
export function reference(s: { publisher?: string; published_at?: string; citation?: SourceCitation }): string {
	const authors = Array.isArray(s.citation?.authors) ? s.citation.authors : [];
	const by = authors.length > 3 ? t('source.etAl', { x: authors[0] }) : authors.join(', ');
	return [by, s.publisher, s.published_at?.slice(0, 4)].filter(Boolean).join(', ');
}
