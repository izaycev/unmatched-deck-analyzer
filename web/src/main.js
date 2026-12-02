import { createApp } from 'vue'
import { createVuetify } from 'vuetify'
import {
  VApp, VMain, VAlert, VBtn, VCard, VCardText, VChip, VDialog,
  VPagination, VProgressLinear, VSelect, VTable, VTextField,
} from 'vuetify/components'
import { aliases, mdi } from 'vuetify/iconsets/mdi-svg'
import { ru } from 'vuetify/locale'
import 'vuetify/styles'
import App from './App.vue'
import './style.css'

const vuetify = createVuetify({
  components: {
    VApp, VMain, VAlert, VBtn, VCard, VCardText, VChip, VDialog,
    VPagination, VProgressLinear, VSelect, VTable, VTextField,
  },
  icons: { defaultSet: 'mdi', aliases, sets: { mdi } },
  locale: { locale: 'ru', messages: { ru } },
  theme: {
    defaultTheme: 'catalog',
    themes: {
      catalog: {
        dark: true,
        colors: {
          background: '#141716',
          surface: '#1b201d',
          primary: '#d3eb86',
        },
      },
    },
  },
})

createApp(App).use(vuetify).mount('#app')
