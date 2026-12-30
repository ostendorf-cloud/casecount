// SPDX-License-Identifier: Elastic-2.0
export default defineNuxtPlugin({
  // Capture before the router copies the URL into history and locale links.
  name: 'invitation',
  order: -100,
  setup() {
    let proof = ''
    if (location.pathname.endsWith('/join') && location.hash) {
      proof = location.hash.slice(1)
      history.replaceState(null, '', location.pathname)
    }
    function takeInvitation() {
      const value = proof
      proof = ''
      return value
    }
    return { provide: { takeInvitation, hasInvitation: () => Boolean(proof) } }
  },
})
