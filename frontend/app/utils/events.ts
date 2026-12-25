export function shortcutLetter(event: KeyboardEvent): string {
  const letter = /^[a-z]$/i.test(event.key) ? event.key : event.code.replace(/^Key/, '')
  return letter.toLowerCase()
}

export function isOnButton(event: Event): boolean {
  return event.target instanceof Element && event.target.closest('button') !== null
}
