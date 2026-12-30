// SPDX-License-Identifier: Elastic-2.0

;(function () {
  try {
    var languages = ['en-US', 'de-DE']
    var target = languages[0]
    var preferred =
      navigator.languages && navigator.languages.length ? navigator.languages : [navigator.language]
    for (var i = 0; i < preferred.length; i++) {
      var tag = String(preferred[i]).toLowerCase()
      var match = languages.filter(function (code) {
        return code.slice(0, 2).toLowerCase() === tag.split('-')[0]
      })[0]
      if (match) {
        target = match
        break
      }
    }
    // The site may live below a path: the script sits at the root of the site.
    var base = new URL(document.currentScript.src).pathname.replace(/choose-language\.js$/, '')
    window.location.replace(base + target + '/' + window.location.search + window.location.hash)
  } catch (error) {
    // The links on the page still work.
  }
})()
