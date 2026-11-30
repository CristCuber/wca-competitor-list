// The GitHub Pages version of the local web page (web/index.html): the same
// screens, drawn here, with the check-in PDFs made by the Go code compiled
// to WebAssembly (cmd/wasm), which sets window.wcaList.
"use strict";

(function () {
  var form = document.getElementById("search");
  var input = form.elements.id;
  var button = form.querySelector("button");
  var errorBox = document.getElementById("error");
  var result = document.getElementById("result");

  var view = null;        // the loaded competition (cmd/wasm/view.go)
  var currentKey = "";    // the file in the preview
  var previewURL = "";    // blob URL of that file's PDF

  var DOWNLOAD_ICON = '<svg viewBox="0 0 24 24" aria-hidden="true"><path d="M12 3v12M7 10l5 5 5-5M5 21h14"/></svg>';

  function esc(s) {
    return String(s).replace(/[&<>"']/g, function (c) {
      return { "&": "&amp;", "<": "&lt;", ">": "&gt;", '"': "&quot;", "'": "&#39;" }[c];
    });
  }
  function plural(n, one, many) { return n === 1 ? one : many; }

  function setBusy(text) {
    button.disabled = Boolean(text);
    button.textContent = text || "Load competition";
  }

  function showError(title, message) {
    errorBox.innerHTML = '<div class="box error" role="alert"><strong>' + esc(title) + "</strong> " + esc(message) + "</div>";
  }

  function fileByKey(key) {
    return view.files.filter(function (f) { return f.key === key; })[0];
  }

  // Start the Go program; it calls wcaListReady when wcaList is set.
  window.wcaListReady = function () {
    setBusy("");
    var id = new URLSearchParams(location.search).get("id");
    if (id) {
      input.value = id;
      load(id);
    } else {
      input.focus();
    }
  };
  var go = new Go();
  (function start() {
    var streaming = WebAssembly.instantiateStreaming
      ? WebAssembly.instantiateStreaming(fetch("app.wasm"), go.importObject)
      : Promise.reject(new Error("no streaming"));
    streaming.catch(function () {
      // A server that does not send application/wasm: load it the slow way.
      return fetch("app.wasm")
        .then(function (r) {
          if (!r.ok) throw new Error("HTTP " + r.status);
          return r.arrayBuffer();
        })
        .then(function (b) { return WebAssembly.instantiate(b, go.importObject); });
    }).then(function (r) {
      go.run(r.instance);
    }).catch(function (e) {
      button.textContent = "Unavailable";
      showError("The page could not start.", e.message + ". Reload the page to try again.");
    });
  })();

  function load(text) {
    setBusy("Loading…");
    errorBox.innerHTML = "";
    return window.wcaList.load(text).then(function (json) {
      view = JSON.parse(json);
      input.value = view.competitionId;
      history.replaceState(null, "", "?id=" + encodeURIComponent(view.competitionId));
      document.title = view.competitionId + " · WCA Competitor List";
      render();
      if (fileByKey(view.preview).count > 0) return preview(view.preview);
    }).catch(function (e) {
      view = null;
      result.innerHTML = "";
      showError("Could not load the competition.", e.message);
    }).then(function () { setBusy(""); });
  }

  function render() {
    var html = "";
    var issues = view.nameIssues;
    if (issues.length) {
      html += '<section class="box warn issues">' +
        "<h2>" + issues.length + " first-timer " + plural(issues.length, "name", "names") + " must be fixed on the WCA website first</h2>" +
        "<p>These competitors are <strong>not in the check-in files</strong>. Fix their names on the WCA website " +
        "(the competitor can edit it in their WCA profile, or ask a WCA Delegate), then press <strong>Load competition</strong> again. " +
        '<a href="' + esc(view.competitionUrl) + '" target="_blank" rel="noopener">Open the competition on WCA ↗</a></p>' +
        '<div class="issue-actions">' +
        '<a class="btn" href="' + esc(view.registrationsUrl) + '" target="_blank" rel="noopener">Edit registrations on WCA ↗</a>' +
        '<span class="hint">For the competition\'s organizers and Delegates: sign in to WCA first.</span></div>' +
        '<div class="scroll"><table><thead><tr><th>ID</th><th>Name on WCA</th><th>What is wrong</th><th>How to fix</th></tr></thead><tbody>' +
        issues.map(function (n) {
          return "<tr><td>" + n.registrantId + '</td><td class="wcaname">' + esc(n.name) + '</td><td class="problem">' +
            esc(n.problem) + "</td><td>" + esc(n.fix) + "</td></tr>";
        }).join("") +
        "</tbody></table></div></section>";
    }

    var any = view.files.some(function (f) { return f.count > 0; });
    html += '<div class="files-head"><h2>' + esc(view.competitionId) + "</h2>" +
      (any ? '<button class="btn" type="button" data-zip title="Both PDFs in one zip file">' + DOWNLOAD_ICON + "Download both (.zip)</button>" : "") +
      '</div><div class="files">' +
      view.files.map(function (f) {
        return '<div class="file" data-file="' + esc(f.key) + '">' +
          '<div class="label">' + esc(f.label) + "</div>" +
          '<div class="count">' + f.count + " <span>" + plural(f.count, "competitor", "competitors") + "</span></div>" +
          '<div class="name">' + esc(f.name) + "</div>" +
          (f.count > 0
            ? '<div class="actions"><button class="btn ghost" type="button" data-preview="' + esc(f.key) + '">Preview</button>' +
              '<button class="btn" type="button" data-download="' + esc(f.key) + '">Download</button></div>'
            : '<p class="empty">No competitors in this list, so there is nothing to download.</p>') +
          "</div>";
      }).join("") +
      "</div>";

    html += any
      ? '<section class="preview" id="preview"><header><span>Preview: <strong></strong></span>' +
        '<button class="btn" type="button" data-download="">Download this PDF</button></header>' +
        '<iframe title="Preview"></iframe></section>'
      : '<div class="box warn">This competition has no accepted competitors yet, so there are no check-in lists.</div>';
    result.innerHTML = html;
  }

  function pdfBlob(key) {
    return window.wcaList.pdf(key).then(function (bytes) {
      return new Blob([bytes], { type: "application/pdf" });
    });
  }

  function preview(key) {
    return pdfBlob(key).then(function (blob) {
      var f = fileByKey(key);
      if (previewURL) URL.revokeObjectURL(previewURL);
      previewURL = URL.createObjectURL(blob);
      currentKey = key;

      var section = document.getElementById("preview");
      section.querySelector("strong").textContent = f.name;
      section.querySelector("[data-download]").dataset.download = key;
      var frame = section.querySelector("iframe");
      frame.title = "Preview of " + f.name;
      frame.src = previewURL;

      result.querySelectorAll(".file").forEach(function (card) {
        var on = card.dataset.file === key;
        card.classList.toggle("current", on);
        var b = card.querySelector("[data-preview]");
        if (!b) return;
        b.textContent = on ? "Previewing" : "Preview";
        if (on) b.setAttribute("aria-current", "true"); else b.removeAttribute("aria-current");
      });
    });
  }

  function save(blob, name) {
    var a = document.createElement("a");
    a.href = URL.createObjectURL(blob);
    a.download = name;
    document.body.appendChild(a);
    a.click();
    a.remove();
    setTimeout(function () { URL.revokeObjectURL(a.href); }, 60000);
  }

  // While a file is being made, its button says so and cannot be pressed again.
  function busyButton(b, text, work) {
    var label = b.innerHTML;
    b.disabled = true;
    b.textContent = text;
    errorBox.innerHTML = "";
    return work().catch(function (e) {
      showError("Could not make the file.", e.message);
    }).then(function () {
      b.disabled = false;
      var key = b.dataset.preview;
      b.innerHTML = key === undefined ? label : key === currentKey ? "Previewing" : "Preview";
    });
  }

  form.addEventListener("submit", function (e) {
    e.preventDefault();
    if (window.wcaList && !button.disabled) load(input.value);
  });

  result.addEventListener("click", function (e) {
    var b = e.target.closest("button");
    if (!b || !view) return;
    if (b.dataset.preview !== undefined) {
      if (b.dataset.preview === currentKey) {
        document.getElementById("preview").scrollIntoView({ behavior: "smooth" });
        return;
      }
      busyButton(b, "Loading…", function () {
        return preview(b.dataset.preview).then(function () {
          document.getElementById("preview").scrollIntoView({ behavior: "smooth" });
        });
      });
    } else if (b.dataset.download !== undefined) {
      var f = fileByKey(b.dataset.download);
      busyButton(b, "Preparing…", function () {
        return pdfBlob(f.key).then(function (blob) { save(blob, f.name); });
      });
    } else if (b.dataset.zip !== undefined) {
      busyButton(b, "Preparing…", function () {
        return window.wcaList.zip().then(function (bytes) {
          save(new Blob([bytes], { type: "application/zip" }), view.zipName);
        });
      });
    }
  });
})();
