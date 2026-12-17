import '@fontsource/nunito/700.css'
import '@fontsource/nunito/800.css'
import '@fontsource/golos-text/400.css'
import '@fontsource/golos-text/500.css'
import '@fontsource/golos-text/600.css'
import './styles/tokens.css'
import './styles/bundle.css'
import './styles/app.css'
import { mount } from 'svelte'
import App from './App.svelte'

document.body.classList.add('z-root')
mount(App, { target: document.getElementById('app') })

if ('serviceWorker' in navigator && location.protocol !== 'file:') {
  navigator.serviceWorker.register('/sw.js').catch(() => {})
}
