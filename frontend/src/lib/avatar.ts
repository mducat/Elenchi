/** A stable colour per handle, as the hue of its avatar. */
export const hue = (handle: string) => [...handle].reduce((n, c) => (n * 31 + c.charCodeAt(0)) % 360, 7);
