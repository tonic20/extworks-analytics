import './analytics.js'

const gallery = document.querySelector('#gallery')
const image = gallery.querySelector('img')
for (const trigger of document.querySelectorAll('.preview')) {
  trigger.addEventListener('click', () => {
    const source = trigger.querySelector('img')
    image.src = source.currentSrc
    image.alt = source.alt
    gallery.showModal()
    gallery.scrollTop = 0
  })
}
gallery.addEventListener('click', (event) => {
  if (event.target === gallery) gallery.close()
})
