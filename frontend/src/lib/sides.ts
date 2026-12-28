import { t } from './i18n.svelte';
import type { ShownSide } from './types';

/** A side as others read it. */
export const sideText = (s: ShownSide) => (s.stance === 'UNDECIDED' ? t('side.UNDECIDED') : t(`side.${s.stance}`, { x: s.answer?.text ?? '' }));
