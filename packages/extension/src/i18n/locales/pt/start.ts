import type { tLocale } from '../en'

export const start: tLocale['start'] = {
  workEyebrow: 'Bem-vindo ao LazyHundred',
  workTitle: 'Que tipo de trabalho procuras?',
  workLead: 'Escolhe uma ou mais áreas. Podes mudar isto quando quiseres.',
  kinds: {
    sales: { label: 'Vendas', hint: 'SDR, account executive, gestor de clientes' },
    marketing: { label: 'Marketing', hint: 'Conteúdo, SEO, anúncios, redes sociais' },
    support: { label: 'Apoio ao cliente', hint: 'Chat, email, customer success' },
    finance: { label: 'Finanças', hint: 'Contabilidade, contas a pagar e a receber' },
    admin: { label: 'Administrativo / VA', hint: 'Assistente, operações, introdução de dados' },
    tech: { label: 'Tecnologia', hint: 'Programador, QA, suporte de TI' },
    engineering: { label: 'Engenharia', hint: 'Mecânica, civil, elétrica' },
  },
  somethingElse: 'Outra coisa',
  somethingElseHint: 'Diz-nos que função procuras',
  rolePlaceholder: 'Escreve a função, por exemplo “codificador clínico”',
  countryLabel: 'Vives em',
  countryHint: 'Muitas vagas indicam de que países te podes candidatar. Usamos isto para mostrar só vagas que podes aceitar.',
  countryPick: 'Escolhe o teu país',
  countrySearch: 'Procurar país',
  countryNone: 'Nenhum país encontrado',
  showJobs: 'Mostrar vagas',

  signinEyebrow: 'Quase lá',
  signinTitle: 'Inicia sessão para ver as tuas vagas',
  signinLead: 'A tua lista, o teu perfil e as tuas candidaturas ficam guardados na tua conta, por isso não perdes nada se mudares de computador.',
  google: 'Continuar com Google',
  linkedin: 'Continuar com o LinkedIn',


  guest: {
    jobsBanner: 'Inicia sessão para guardar vagas, candidatar-te mais depressa e receber sugestões à tua medida.',
    moreJobs: 'Inicia sessão para ver mais vagas.',
    profile: { title: 'O teu perfil', lead: 'Inicia sessão para criar o teu perfil uma só vez. Preenche cada candidatura e fica na tua conta.' },
    cvs: { title: 'Os teus CV', lead: 'Inicia sessão para criar CV e adaptar um a cada vaga. Ficam na tua conta.' },
    account: { title: 'Não tens sessão iniciada', lead: 'Inicia sessão para teres o perfil, os CV e as candidaturas na tua conta, em qualquer computador.' },
  },

  errors: {
    OFFLINE: 'Não foi possível ligar ao LazyHundred. Verifica a tua ligação à internet e tenta de novo.',
    RATE_LIMITED: 'Demasiadas tentativas. Espera um minuto e tenta de novo.',
    CANCELLED: 'O início de sessão foi fechado antes de terminar.',
    other: 'Não foi possível iniciar sessão. Tenta de novo daqui a pouco.',
  },
}
