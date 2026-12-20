import type { tLocale } from '../en'

export const start: tLocale['start'] = {
  workEyebrow: 'Te damos la bienvenida a LazyHundred',
  workTitle: '¿Qué tipo de trabajo buscas?',
  workLead: 'Elige una o más áreas. Puedes cambiarlo cuando quieras.',
  kinds: {
    sales: { label: 'Ventas', hint: 'SDR, ejecutivo de cuentas, account manager' },
    marketing: { label: 'Marketing', hint: 'Contenido, SEO, anuncios, redes sociales' },
    support: { label: 'Atención al cliente', hint: 'Chat, correo, customer success' },
    finance: { label: 'Finanzas', hint: 'Contabilidad, cuentas por pagar y por cobrar' },
    admin: { label: 'Administración / VA', hint: 'Asistente, operaciones, captura de datos' },
    tech: { label: 'Tecnología', hint: 'Desarrollo, QA, soporte IT' },
    engineering: { label: 'Ingeniería', hint: 'Mecánica, civil, eléctrica' },
  },
  somethingElse: 'Otra cosa',
  somethingElseHint: 'Dinos qué puesto buscas',
  rolePlaceholder: 'Escribe el puesto, por ejemplo «codificador médico»',
  countryLabel: 'Vives en',
  countryHint: 'Muchas ofertas indican desde qué países se puede postular. Lo usamos para mostrarte solo empleos que puedes aceptar.',
  countryPick: 'Elige tu país',
  countrySearch: 'Buscar país',
  countryNone: 'Ningún país coincide',
  showJobs: 'Ver empleos',

  signinEyebrow: 'Ya casi está',
  signinTitle: 'Inicia sesión para ver tus empleos',
  signinLead: 'Tu lista, tu perfil y tus solicitudes se guardan en tu cuenta, así no pierdes nada si cambias de ordenador.',
  google: 'Continuar con Google',
  linkedin: 'Continuar con LinkedIn',


  guest: {
    jobsBanner: 'Inicia sesión para guardar empleos, postular más rápido y recibir sugerencias a tu medida.',
    moreJobs: 'Inicia sesión para ver más empleos.',
    profile: { title: 'Tu perfil', lead: 'Inicia sesión para crear tu perfil una sola vez. Rellena cada solicitud y se guarda en tu cuenta.' },
    cvs: { title: 'Tus CV', lead: 'Inicia sesión para crear CV y adaptar uno a cada empleo. Se quedan en tu cuenta.' },
    account: { title: 'No has iniciado sesión', lead: 'Inicia sesión para tener tu perfil, tus CV y tus solicitudes en tu cuenta, en cualquier ordenador.' },
  },

  errors: {
    OFFLINE: 'No podemos conectar con LazyHundred. Revisa tu conexión a internet e inténtalo de nuevo.',
    RATE_LIMITED: 'Demasiados intentos. Espera un minuto y vuelve a intentarlo.',
    CANCELLED: 'El inicio de sesión se cerró antes de terminar.',
    other: 'No se pudo iniciar sesión. Inténtalo de nuevo en un momento.',
  },
}
