import { t } from './i18n.svelte';

/** What a debate can be about: the list of the server (`Theme` in openapi.yaml). */
export const THEMES = ['CITIES', 'CULTURE', 'ECONOMY', 'EDUCATION', 'ENVIRONMENT', 'ETHICS', 'HEALTH', 'JUSTICE', 'POLITICS', 'SCIENCE', 'SOCIETY', 'TECHNOLOGY', 'WORLD'] as const;
export type Theme = (typeof THEMES)[number];
export const MAX_THEMES = 3; // per debate

export const themeName = (theme: Theme) => t(`theme.${theme}`);
/** In the order that the reader's language gives them. */
export const byName = (themes: readonly Theme[]) => [...themes].sort((a, b) => themeName(a).localeCompare(themeName(b)));
