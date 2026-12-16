// The bundler's `?url` import (Vite, in both apps): the asset's address.
declare module '*?url' {
  const url: string
  export default url
}
