import { createVuetify } from 'vuetify'
import { zhHant } from 'vuetify/locale'
import 'vuetify/styles'

export const vuetify = createVuetify({
  locale: { locale: 'zhHant', fallback: 'zhHant', messages: { zhHant } },
  defaults: {
    VBtn: { variant: 'outlined', density: 'comfortable', rounded: 'lg', ripple: false },
    VAlert: { density: 'compact', variant: 'tonal', rounded: 'lg' },
  },
  theme: {
    defaultTheme: 'system',
    themes: {
      light: {
        colors: {
          background: '#eef1f7', surface: '#ffffff', 'on-surface': '#19243b',
          primary: '#3649b8', 'on-primary': '#ffffff', error: '#a52d3d',
          info: '#3650a2', success: '#17664e', warning: '#805410',
          muted: '#51617b', divider: '#d9e0ec', soft: '#f4f6fb', selected: '#e7ecff',
          rise: '#ac2d40', fall: '#087052', favorite: '#865500',
        },
      },
      dark: {
        colors: {
          background: '#101726', surface: '#182234', 'on-surface': '#e6ebfa',
          primary: '#b4c0ff', 'on-primary': '#17224d', error: '#ff9da9',
          info: '#aebdff', success: '#8fdec5', warning: '#f4cd86',
          muted: '#adb9d1', divider: '#34405a', soft: '#202c42', selected: '#2c3b65',
          rise: '#ff8e9c', fall: '#70d7b4', favorite: '#f2c77b',
        },
      },
    },
  },
})
