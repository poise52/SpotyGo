export default defineNuxtPlugin(() => {
  function mark(event: Event) {
    if (event.target instanceof HTMLImageElement) {
      event.target.toggleAttribute('data-broken', event.type === 'error')
    }
  }

  document.addEventListener('error', mark, true)
  document.addEventListener('load', mark, true)
})
