# WPT test data (DOM Traversal / Nodes / Events / Ranges / Parsing / Collections / Lists / Abort / Sanitizer / Custom Elements / Shadow DOM / Console / HR-Time / Web Locks / Storage / Quirks / Compat / CORS / Cookies / WebIDL / UI Events / Resize Observer / Intersection Observer / HTML Syntax / HTML Web App APIs / HTML DOM / CSS Flexbox / CSS Grid / CSS Cascade / CSS Selectors / CSSOM / Observable / Encoding)

Vendored subset of [web-platform-tests/wpt](https://github.com/web-platform-tests/wpt)
for the WPT testharness harness (Issues #858, #864, #900, #909, #924, #925, #944, #945, #946, #947, #943, #942, #941, #940, #939, #938, #937, #936, #935, #934, #933, #931, #932, #930, #929, #928, #908, #913). The tests run only via
`just test-wpt`; the normal test suite does not read this directory.

## Contents and provenance

| Path | Source in WPT | Files |
|---|---|---|
| `resources/testharness.js`, `resources/testharnessreport.js` | `resources/` | 2 |
| `resources/check-layout-th.js` (shared helper for the quirks table-cell suite) | `resources/` | 1 |
| `dom/common.js`, `dom/constants.js` | `dom/` | 2 |
| `dom/traversal/*.html` | `dom/traversal/` | 17 |
| `dom/traversal/support/assert-node.js`, `dom/traversal/support/empty-document.html` | `dom/traversal/support/` | 2 |
| `dom/nodes/*.html` (top level only) | `dom/nodes/` | 239 |
| `dom/nodes/*.js` (top level only, shared test scripts such as `attributes.js`, `creators.js`, `productions.js`) | `dom/nodes/` | 21 |
| `dom/nodes/Element-getElementsByTagName-change-document-HTMLNess-iframe.xml` | `dom/nodes/` | 1 |
| `common/dummy.xml`, `common/dummy.xhtml` (iframe documents for the `Document.createElement` / `createElementNS` suites) | `common/` | 2 |
| `dom/nodes/support/NodeList-static-length-tampered.js` | `dom/nodes/support/` | 1 |
| `dom/events/*.html` (top level only) | `dom/events/` | 92 |
| `dom/events/resources/*` (frame documents and shared scripts) | `dom/events/resources/` | 7 |
| `dom/ranges/*.html` (top level only), `dom/ranges/Range-mutations.js` | `dom/ranges/` | 54 |
| `domparsing/*.html` (top level only), `domparsing/insert_adjacent_html.js` | `domparsing/` | 96 |
| `domparsing/resources/*` (frame documents and shared scripts for the DOMParser URL suites, and `slow.sub.js` for the external-script suites) | `domparsing/resources/` | 9 |
| `dom/collections/*.html` (top level only) | `dom/collections/` | 12 |
| `dom/lists/*.html` (top level only) | `dom/lists/` | 5 |
| `dom/abort/*.html` (top level only) | `dom/abort/` | 3 |
| `dom/observable/tentative/*` (top level only; `.any.js` / `.window.js` sources and HTML suites) | `dom/observable/tentative/` | 31 |
| `dom/observable/tentative/resources/*` (frame documents of the two incumbent suites) | `dom/observable/tentative/resources/` | 2 |
| `encoding/*` (top level only; `.any.js` / `.window.js` sources and HTML suites) | `encoding/` | 45 |
| `encoding/streams/**` (without `crashtests/`) | `encoding/streams/` | 16 |
| `encoding/resources/*` (shared scripts and frame documents) | `encoding/resources/` | 18 |
| `encoding/legacy-mb-*/**` (suites, encoders / decoders with their index tables, and the frame documents) | `encoding/legacy-mb-*/` | 155 |
| `common/subset-tests.js` (shared helper that runs the subtests a `?first-last` variant names) | `common/` | 1 |
| `common/utils.js` (shared helper for the collections GC and domparsing stream suites) | `common/` | 1 |
| `sanitizer-api/*.html` (top level only) | `sanitizer-api/` | 50 |
| `sanitizer-api/*.sub.dat` (html5lib testcase data that four suites fetch) | `sanitizer-api/` | 5 |
| `sanitizer-api/support/*` | `sanitizer-api/support/` | 3 |
| `trusted-types/support/helper.sub.js` (helper for the sanitizer-api and domparsing Trusted Types suites; it contains no `{{...}}` variables, so it is vendored unsubstituted under its real name) | `trusted-types/support/` | 1 |
| `mathml/support/mathml-fragments.js` (helper for the sanitizer-api navigation / javascript-url suites) | `mathml/support/` | 1 |
| `common/rendering-utils.js` (shared helper for the sanitizer-api navigation suites) | `common/` | 1 |
| `custom-elements/*.html` (top level only) | `custom-elements/` | 56 |
| `custom-elements/resources/*` (frame documents and shared scripts) | `custom-elements/resources/` | 4 |
| `shadow-dom/*.html` (top level only) | `shadow-dom/` | 130 |
| `shadow-dom/resources/*` (shared scripts) | `shadow-dom/resources/` | 4 |
| `html/resources/common.js` (shared helper for the shadow-dom attachShadow namespace suite) | `html/resources/` | 1 |
| `console/*.html` (top level only) | `console/` | 6 |
| `console/helper.js` (shared helper for the console BiDi suites) | `console/` | 1 |
| `hr-time/*.html` (top level only) | `hr-time/` | 15 |
| `hr-time/resources/*` (frame documents and shared scripts) | `hr-time/resources/` | 12 |
| `web-locks/*.html` (top level only; all seven are `.https.html`) | `web-locks/` | 7 |
| `web-locks/resources/*` (frame documents, worker scripts and shared helpers for the web-locks suites) | `web-locks/resources/` | 9 |
| `storage/*.html` (top level only; all four are `.https.html`) | `storage/` | 4 |
| `storage/helpers.js` (shared helper for the storage suites) | `storage/` | 1 |
| `storage/resources/*` (frame documents, worker script and shared helpers for the partitioned storage suites) | `storage/resources/` | 5 |
| `quirks/*.html` (top level only) | `quirks/` | 55 |
| `quirks/support/test-ref-iframe.js` (helper for the quirks reftests) | `quirks/support/` | 1 |
| `compat/*.html` (top level only) | `compat/` | 74 |
| `cors/*.html` (top level only; the area's only two `.html` suites, both `.sub` / server-driven) | `cors/` | 2 |
| `cookies/*.html` (top level only; the area's only three top-level suites — the rest of the area lives in topic subdirectories, see below) | `cookies/` | 3 |
| `webidl/*.html` (top level only; the area's only top-level suite) | `webidl/` | 1 |
| `webidl/ecmascript-binding/*.html` (top level only) | `webidl/ecmascript-binding/` | 21 |
| `webidl/ecmascript-binding/support/*` (frame document and shared scripts for the binding suites) | `webidl/ecmascript-binding/support/` | 3 |
| `common/sab.js` (shared helper for the webidl [AllowShared] / [AllowResizable] suites) | `common/` | 1 |
| `uievents/*.html` (top level only; the area's only three top-level suites — the rest of the area lives in topic subdirectories, see below) | `uievents/` | 3 |
| `resize-observer/*.html` (top level only) | `resize-observer/` | 40 |
| `resize-observer/resources/*` (frame documents, the shared ResizeTestHelper script and the image observe-006 loads) | `resize-observer/resources/` | 4 |
| `intersection-observer/*.html` (top level only) | `intersection-observer/` | 121 |
| `intersection-observer/resources/*` (frame documents, the shared intersection-observer-test-utils script and the OBB filter SVG) | `intersection-observer/resources/` | 24 |

| `html/syntax/parsing/*.html` (top level only) | `html/syntax/parsing/` | 59 |
| `html/syntax/parsing/named-character-references-data.js` (entity table for the named-character-references suite) | `html/syntax/parsing/` | 1 |
| `html/syntax/parsing/resources/*` (the html5lib runner scripts and the `.dat` testcase files the three `html5lib_*` suites load) | `html/syntax/parsing/resources/` | 66 |
| `html/syntax/parsing/support/*` (frame documents and helper scripts) | `html/syntax/parsing/support/` | 11 |
| `html/syntax/charset/*.html` (top level only) | `html/syntax/charset/` | 35 |
| `html/syntax/charset/resources/bogus-charset.html` (frame document for the inheritance suites) | `html/syntax/charset/resources/` | 1 |
| `html/syntax/parsing-html-fragments/*.html` (top level only) | `html/syntax/parsing-html-fragments/` | 15 |
| `html/syntax/parsing-html-fragments/support/*` (encoding test stylesheets) | `html/syntax/parsing-html-fragments/support/` | 4 |
| `html/syntax/parsing-xml-fragments/*.html` (top level only) | `html/syntax/parsing-xml-fragments/` | 1 |
| `html/syntax/serializing-html-fragments/*.html` (top level only) | `html/syntax/serializing-html-fragments/` | 9 |
| `html/syntax/serializing-xml-fragments/*.html` (top level only) | `html/syntax/serializing-xml-fragments/` | 1 |
| `html/syntax/xmldecl/*.html` (top level only) | `html/syntax/xmldecl/` | 3 |
| `html/syntax/xmldecl/support/*` (frame documents in assorted encodings and the shared test_support.js; the wptserve handler `trickle.py` is not vendored) | `html/syntax/xmldecl/support/` | 94 |
| `html/syntax/speculative-charset/*.html` (top level only; its only suite is skipped as a wptserve-handler suite) | `html/syntax/speculative-charset/` | 1 |
| `html/dom/*.html` (top level only) | `html/dom/` | 23 |
| `html/dom/*.js` (top level only: reflection.js, the new/original harnesses and the elements-*.js data tables the reflection suites load) | `html/dom/` | 14 |
| `html/dom/resources/self-origin-subframe.html` (frame document for the self-origin suite) | `html/dom/resources/` | 1 |
| `html/dom/directionality/*.html` (top level only; a reftest and its reference page, both skipped) | `html/dom/directionality/` | 2 |
| `html/dom/documents/dom-tree-accessors/*.html` (top level only) | `html/dom/documents/dom-tree-accessors/` | 42 |
| `html/dom/documents/dom-tree-accessors/cross-domain.js` (shared helper) | `html/dom/documents/dom-tree-accessors/` | 1 |
| `html/dom/documents/dom-tree-accessors/document.getElementsByName/*.html` (top level only) | `html/dom/documents/dom-tree-accessors/document.getElementsByName/` | 9 |
| `html/dom/documents/resource-metadata-management/*.html` (top level only) | `html/dom/documents/resource-metadata-management/` | 13 |
| `html/dom/documents/resource-metadata-management/support/*` (shared helper for the lastModified suites) | `html/dom/documents/resource-metadata-management/support/` | 1 |
| `html/dom/elements/*.html` (top level only; the directory's only direct suite) | `html/dom/elements/` | 1 |
| `html/dom/elements/elements-in-the-dom/*.html` (top level only) | `html/dom/elements/elements-in-the-dom/` | 2 |
| `html/dom/elements/global-attributes/*.html` (top level only) | `html/dom/elements/global-attributes/` | 238 |
| `html/dom/elements/global-attributes/dir-shadow-utils.js` (shared helper), `html/dom/elements/global-attributes/cdata-iframe.xhtml` (frame document for the cdata-dir_auto suite) | `html/dom/elements/global-attributes/` | 2 |
| `html/dom/elements/images/*.html` (top level only; its only suite is skipped as a wptserve-handler suite) | `html/dom/elements/images/` | 1 |
| `html/dom/elements/requirements-relating-to-bidirectional-algorithm-formatting-characters/*.html` (top level only; all 27 are reftests, skipped) | `html/dom/elements/requirements-relating-to-bidirectional-algorithm-formatting-characters/` | 27 |
| `html/dom/elements/the-innertext-and-outertext-properties/*.html` (top level only) | `html/dom/elements/the-innertext-and-outertext-properties/` | 11 |
| `html/dom/elements/the-innertext-and-outertext-properties/getter-tests.js`, `html/dom/elements/the-innertext-and-outertext-properties/innertext-setter-tests.js` (shared test scripts) | `html/dom/elements/the-innertext-and-outertext-properties/` | 2 |
| `html/dom/partial-updates/tentative/*.html` (top level only; all three are skipped as wptserve-handler suites) | `html/dom/partial-updates/tentative/` | 3 |
| `html/dom/partial-updates/tentative/fragment/*.html` (top level only; all fifteen are skipped as wptserve suites) | `html/dom/partial-updates/tentative/fragment/` | 15 |
| `html/dom/partial-updates/tentative/resources/*` (frame template and included text; the chunked-html.py / delay.py handlers are not vendored) | `html/dom/partial-updates/tentative/resources/` | 2 |
| `html/dom/render-blocking/*.html` (top level only) | `html/dom/render-blocking/` | 79 |
| `html/dom/render-blocking/resources/*` (frame document for the expect-* suites) | `html/dom/render-blocking/resources/` | 1 |
| `html/dom/render-blocking/support/*` (shared scripts, dummy modules and the target stylesheet) | `html/dom/render-blocking/support/` | 6 |
| `html/semantics/resources/resource-test-helpers.js` (shared helper for the render-blocking frame document) | `html/semantics/resources/` | 1 |

| `html/webappapis/animation-frames/*.html` (top level only) | `html/webappapis/animation-frames/` | 13 |
| `html/webappapis/dynamic-markup-insertion/closing-the-input-stream/*.html` (top level only; the area's only HTML suite) | `html/webappapis/dynamic-markup-insertion/closing-the-input-stream/` | 1 |
| `html/webappapis/dynamic-markup-insertion/document-write/*` (top level only: the `.html` suites plus the numbered shared scripts, the module scripts and `original-id.json` they load) | `html/webappapis/dynamic-markup-insertion/document-write/` | 116 |
| `html/webappapis/dynamic-markup-insertion/document-write/resources/*` (frame documents and a shared script) | `html/webappapis/dynamic-markup-insertion/document-write/resources/` | 5 |
| `html/webappapis/dynamic-markup-insertion/document-writeln/*` (top level only: two `.html` suites and `original-id.json`) | `html/webappapis/dynamic-markup-insertion/document-writeln/` | 3 |
| `html/webappapis/dynamic-markup-insertion/html-unsafe-methods/*.html` (top level only) | `html/webappapis/dynamic-markup-insertion/html-unsafe-methods/` | 13 |
| `html/webappapis/dynamic-markup-insertion/html-unsafe-methods/resources/*` (frame documents and shared scripts) | `html/webappapis/dynamic-markup-insertion/html-unsafe-methods/resources/` | 7 |
| `html/webappapis/dynamic-markup-insertion/opening-the-input-stream/*` (top level only: the `.html` suites and one data text file) | `html/webappapis/dynamic-markup-insertion/opening-the-input-stream/` | 25 |
| `html/webappapis/dynamic-markup-insertion/opening-the-input-stream/resources/*` (frame documents and a shared script; the wptserve Python handlers are not vendored) | `html/webappapis/dynamic-markup-insertion/opening-the-input-stream/resources/` | 17 |
| `html/webappapis/dynamic-markup-insertion/the-innerhtml-property/*` (the area's one suite and the SVG document it parses) | `html/webappapis/dynamic-markup-insertion/the-innerhtml-property/` | 2 |
| `html/webappapis/dynamic-markup-insertion/the-outerhtml-property/*.html` (top level only) | `html/webappapis/dynamic-markup-insertion/the-outerhtml-property/` | 2 |
| `html/webappapis/events/*.html` (top level only) | `html/webappapis/events/` | 2 |
| `html/webappapis/microtask-queuing/*.html` (top level only; the area's only HTML suite — the rest is `.any.js` / `.window.js` sources) | `html/webappapis/microtask-queuing/` | 1 |
| `html/webappapis/scripting/*.html` (top level only; the two `reporterror` suites) | `html/webappapis/scripting/` | 2 |
| `html/webappapis/scripting/event-loops/*.html` (top level only) | `html/webappapis/scripting/event-loops/` | 9 |
| `html/webappapis/scripting/event-loops/resources/*` (frame documents and shared scripts) | `html/webappapis/scripting/event-loops/resources/` | 6 |
| `html/webappapis/scripting/events/*.html` (top level only) | `html/webappapis/scripting/events/` | 31 |
| `html/webappapis/scripting/events/resources/*` (frame documents and a shared script) | `html/webappapis/scripting/events/resources/` | 3 |
| `html/webappapis/scripting/events/event-handler-processing-algorithm-error/*.html` (top level only) | `html/webappapis/scripting/events/event-handler-processing-algorithm-error/` | 12 |
| `html/webappapis/scripting/events/event-handler-processing-algorithm-error/resources/*` (a frame document and shared scripts) | `html/webappapis/scripting/events/event-handler-processing-algorithm-error/resources/` | 3 |
| `html/webappapis/scripting/processing-model-2/*.html` (top level only) | `html/webappapis/scripting/processing-model-2/` | 36 |
| `html/webappapis/scripting/processing-model-2/support/*` (shared scripts) | `html/webappapis/scripting/processing-model-2/support/` | 6 |
| `html/webappapis/scripting/processing-model-2/integration-with-the-javascript-job-queue/*.html` (top level only) | `html/webappapis/scripting/processing-model-2/integration-with-the-javascript-job-queue/` | 4 |
| `html/webappapis/scripting/processing-model-2/integration-with-the-javascript-job-queue/resources/**` (frame documents, including the nested `current/` / `function/` / `relevant/` frame chains, and the upstream README) | `html/webappapis/scripting/processing-model-2/integration-with-the-javascript-job-queue/resources/` | 13 |
| `html/webappapis/scripting/processing-model-2/unhandled-promise-rejections/*.html` (top level only) | `html/webappapis/scripting/processing-model-2/unhandled-promise-rejections/` | 15 |
| `html/webappapis/scripting/processing-model-2/unhandled-promise-rejections/support/*` (shared scripts; the wptserve Python handler is not vendored) | `html/webappapis/scripting/processing-model-2/unhandled-promise-rejections/support/` | 2 |
| `html/webappapis/structured-clone/*` (top level only: two `.html` suites and the shared battery-of-tests scripts) | `html/webappapis/structured-clone/` | 5 |
| `html/webappapis/system-state-and-capabilities/the-navigator-object/*.html` (top level only) | `html/webappapis/system-state-and-capabilities/the-navigator-object/` | 22 |
| `html/webappapis/system-state-and-capabilities/the-navigator-object/resources/*` (a frame document and shared scripts) | `html/webappapis/system-state-and-capabilities/the-navigator-object/resources/` | 3 |
| `html/webappapis/the-windoworworkerglobalscope-mixin/*` (top level only: the area's one suite and the upstream README) | `html/webappapis/the-windoworworkerglobalscope-mixin/` | 2 |
| `html/webappapis/the-windoworworkerglobalscope-mixin/support/*` (the worker scripts the suite would spawn) | `html/webappapis/the-windoworworkerglobalscope-mixin/support/` | 2 |
| `html/webappapis/timers/*.html` (top level only; the rest of the area is `.any.js` sources) | `html/webappapis/timers/` | 7 |
| `html/webappapis/update-rendering/*.html` (top level only; the area's only suite) | `html/webappapis/update-rendering/` | 1 |
| `html/webappapis/user-prompts/*.html` (top level only) | `html/webappapis/user-prompts/` | 5 |
| `html/webappapis/user-prompts/resources/*` (frame documents) | `html/webappapis/user-prompts/resources/` | 2 |
| `css/css-flexbox/*.html` (top level only) | `css/css-flexbox/` | 1371 |
| `css/css-flexbox/support/*` (shared stylesheets, the test images and one script) | `css/css-flexbox/support/` | 51 |
| `css/css-flexbox/abspos/*.html` (top level only) | `css/css-flexbox/abspos/` | 87 |
| `css/css-flexbox/alignment/*.html` (top level only) | `css/css-flexbox/alignment/` | 44 |
| `css/css-flexbox/animation/*.html` (top level only) | `css/css-flexbox/animation/` | 7 |
| `css/css-flexbox/balance/*.html` (top level only) | `css/css-flexbox/balance/` | 72 |
| `css/css-flexbox/flex-lines/*.html` (top level only; all reftests or reference pages, skipped) | `css/css-flexbox/flex-lines/` | 8 |
| `css/css-flexbox/getcomputedstyle/*.html` (top level only) | `css/css-flexbox/getcomputedstyle/` | 76 |
| `css/css-flexbox/intrinsic-size/*.html` (top level only) | `css/css-flexbox/intrinsic-size/` | 45 |
| `css/css-flexbox/order/*.html` (top level only; all reftests or reference pages, skipped) | `css/css-flexbox/order/` | 6 |
| `css/css-flexbox/parsing/*.html` (top level only) | `css/css-flexbox/parsing/` | 30 |
| `css/support/*.js` (the parsing / computed / shorthand / inheritance / interpolation testcommon helpers the flexbox suites load) | `css/support/` | 5 |
| `css/css-grid/*.html` (top level only) | `css/css-grid/` | 116 |
| `css/css-grid/support/*` (a shared script and the image the abspos suites paint) | `css/css-grid/support/` | 2 |
| `css/css-grid/abspos/*.html` (top level only) | `css/css-grid/abspos/` | 339 |
| `css/css-grid/abspos/support/*` (a shared stylesheet, its script variant and an image) | `css/css-grid/abspos/support/` | 3 |
| `css/css-grid/alignment/*.html` (top level only) | `css/css-grid/alignment/` | 438 |
| `css/css-grid/alignment/support/*` (frame images and the style-change script) | `css/css-grid/alignment/support/` | 4 |
| `css/css-grid/animation/*.html` (top level only) | `css/css-grid/animation/` | 17 |
| `css/css-grid/grid-definition/*.html` (top level only) | `css/css-grid/grid-definition/` | 119 |
| `css/css-grid/grid-definition/support/testing-utils.js` | `css/css-grid/grid-definition/support/` | 1 |
| `css/css-grid/grid-items/*.html` (top level only) | `css/css-grid/grid-items/` | 304 |
| `css/css-grid/grid-items/support/*` (frame images and a shared stylesheet) | `css/css-grid/grid-items/support/` | 7 |
| `css/css-grid/grid-lanes/*.html` (top level only; the area's deep subdirectory tree is not vendored, see below) | `css/css-grid/grid-lanes/` | 20 |
| `css/css-grid/grid-model/*.html` (top level only) | `css/css-grid/grid-model/` | 92 |
| `css/css-grid/implicit-grids/*.html` (top level only) | `css/css-grid/implicit-grids/` | 9 |
| `css/css-grid/layout-algorithm/*.html` (top level only) | `css/css-grid/layout-algorithm/` | 125 |
| `css/css-grid/parsing/*.html` (top level only) | `css/css-grid/parsing/` | 61 |
| `css/css-grid/placement/*.html` (top level only) | `css/css-grid/placement/` | 42 |
| `css/css-grid/subgrid/*.html` (top level only) | `css/css-grid/subgrid/` | 196 |
| `css/support/*` (the shared grid / alignment stylesheets, the keyword-class stylesheets and two images the css-grid suites load; the testcommon helpers are in the flexbox row above) | `css/support/` | 6 |
| `images/green-100x50.png` (shared image for the alignment suites) | `images/` | 1 |
| `css/css-cascade/*.html` (top level only) | `css/css-cascade/` | 171 |
| `css/css-cascade/parsing/*.html` (top level only) | `css/css-cascade/parsing/` | 5 |
| `css/css-cascade/resources/*` (the @import / @scope stylesheets the suites load) | `css/css-cascade/resources/` | 4 |
| `css/css-cascade/support/*` (shared stylesheets for the reftests) | `css/css-cascade/support/` | 2 |
| `css/css-cascade/reference/*` (reftest reference pages; not run) | `css/css-cascade/reference/` | 2 |
| `css/support/60x60-green.png` (the image the presentational-hints-rollback suite loads) | `css/support/` | 1 |
| `css/selectors/*.html` (top level only) | `css/selectors/` | 385 |
| `css/selectors/resources/*` (frame documents for the partitioned :visited suites and the image they paint) | `css/selectors/resources/` | 3 |
| `css/selectors/attribute-selectors/*.html` (top level only) | `css/selectors/attribute-selectors/` | 1 |
| `css/selectors/attribute-selectors/attribute-case/*.html` (top level only) | `css/selectors/attribute-selectors/attribute-case/` | 4 |
| `css/selectors/attribute-selectors/attribute-case/resources/*` (frame documents, quirks and XML variants, for the syntax / semantics suites) | `css/selectors/attribute-selectors/attribute-case/resources/` | 4 |
| `css/selectors/i18n/*.html` (top level only) | `css/selectors/i18n/` | 45 |
| `css/selectors/invalidation/*.html` (top level only) | `css/selectors/invalidation/` | 195 |
| `css/selectors/media/*.html` (top level only) | `css/selectors/media/` | 7 |
| `css/selectors/parsing/*.html` (top level only) | `css/selectors/parsing/` | 24 |
| `css/selectors/query/*.html` (top level only) | `css/selectors/query/` | 2 |
| `css/selectors/selectors-4/*.html` (top level only) | `css/selectors/selectors-4/` | 34 |
| `css/support/query-testcommon.js` (shared helper for the selectors query suites) | `css/support/` | 1 |
| `css/cssom/*.html` (top level only) | `css/cssom/` | 313 |
| `css/cssom/stylesheet-same-origin.css`, `css/cssom/getComputedStyle-realm.html.headers` (the stylesheet the same-origin suites load and the wptserve headers of the realm suite) | `css/cssom/` | 2 |
| `css/cssom/resources/*` (the stylesheet the adoptedstylesheets link suite loads) | `css/cssom/resources/` | 1 |
| `css/cssom/support/*` (frame documents, stylesheets, images and the shared getComputedStyle insets helper) | `css/cssom/support/` | 47 |
| `css/css-fonts/support/font-family-keywords.js` (shared helper for the cssom font-family serialization suite) | `css/css-fonts/support/` | 1 |
| `css/support/a-green.css`, `css/support/b-green.css`, `css/support/c-red.css` (the class stylesheets the cssom StyleSheet-properties suite links) | `css/support/` | 3 |



- Snapshot commit: `75c374df604fcf5c0057cee2f519ed69247472df` (2026-12-21)
- License: `LICENSE` — BSD 3-Clause, applies to everything in this directory.
- Only the files listed above were fetched (raw file downloads from the
  pinned commit); the WPT repository was not cloned.

Not vendored, with reasons:

- `.window.js` / `.any.js` sources (e.g. `dom/nodes/adoption.window.js`,
  `dom/events/EventTarget-addEventListener.any.js`): a WPT runner first
  expands them into generated HTML wrappers. Until Issue #908 the
  harness could not do that, so the areas measured before it leave
  these sources out, as the entries below record. It can now (see
  "How the harness uses these files"), so an area can take them in
  when it is measured again; `dom/observable` and `encoding` are the
  only ones that have them so far.
- From `encoding/`: `idlharness.any.js` (needs the idlharness scripts
  and IDL files), `META.yml` / `WEB_FEATURES.yml` (repository metadata),
  `streams/crashtests/`, and the `.headers` and `.py` files, which only
  a WPT server uses. The `.headers` of the legacy suites repeat the
  charset the documents declare in their own `<meta charset>`.
- `dom/observable/tentative/crashtests/` (two `.any.js` crash tests, a
  subdirectory, as below), `dom/observable/WEB_FEATURES.yml`
  (repository metadata) and
  `observable-event-target-window-realm.window.js.headers` (an
  Origin-Agent-Cluster header, which needs a WPT server).
- Non-HTML test documents (`.xhtml`, `.svg`, `.xml`, `.htm`): the harness
  runs testharness HTML files only.
- Subdirectories other than `support/` / `resources/`:
  `dom/nodes/crashtests/` (crash tests, not testharness),
  `dom/nodes/Document-contentType/` and
  `dom/nodes/Document-createElement-namespace-tests/` (data documents for
  the namespace suite), `dom/nodes/insertion-removing-steps/` and
  `dom/nodes/moveBefore/` (script-execution timing and rendering-dependent
  suites), `dom/events/non-cancelable-when-passive/` (needs testdriver
  trusted input), `dom/events/scrolling/` (needs real scrolling and
  animation frames).
- `dom/ranges/crashtests/` (crash tests, not testharness) and
  `dom/ranges/tentative/` (the tentative OpaqueRange API, in a
  subdirectory), `dom/abort/crashtests/`: subdirectories, as above.
  Most of `dom/abort`'s suite is `.any.js` sources (see the first
  bullet), so only its three top-level HTML files are vendored.
- The parsing suites live in WPT's top-level `domparsing/`
  directory (there is no `dom/parsing/`); Issue #900's "parsing"
  area is vendored from there.
- `trusted-types/support/csp-violations.js`: deliberately not
  vendored (Issue #909, measured both ways). The eight suites
  that load it — six in sanitizer-api (the four
  `trustedhtml-unvetted-parser-options*` files,
  `sethtml-with-trustedtypes-createParserOptions-report-only.html`
  and `sethtml-xml-document-sanitizer-report-only.html`) and two
  in domparsing (`stream-html-with-trusted-types-report-only.html`
  / `stream-html-with-trusted-types-reporting.html`) — wait for
  `securitypolicyviolation` events that only the CSP in their
  `.headers` files can produce. Trusted Types support landed in
  Issue #958, but this harness still cannot serve response
  headers, so the events can never fire here: with the helper
  present the files degrade to a single no-results entry and
  stall collection for the full settle window (measured in
  Issue #909), and without it they fail on the helper's absence.
  All eight are therefore classified as skipped in
  `internal/wpttest` (`csp-violation-events`). Revisit when a
  way to apply the `.headers` CSP exists.
- The seven `.any.js` sources of `console/` (`console-is-a-namespace`,
  `console-label-conversion`, `console-log-large-array`,
  `console-log-symbol`, `console-namespace-object-class-string`,
  `console-tests-historical`, `idlharness`): generated HTML
  wrappers are out of scope, as for every other area (see the
  first bullet). These are the suites that would test the console
  object's own semantics without WebDriver BiDi, so the area's
  measured rate below says nothing about them; revisit if the
  harness ever gains `.any.js` expansion.
- `console/META.yml` and `console/WEB_FEATURES.yml`: repository
  metadata, not test content (same as sanitizer-api below).
- Almost all of `web-locks/`: 15 `.https.any.js` sources, one
  `.any.js` source (`non-secure-context`) and one
  `.https.window.js` source (`windows`) are not vendored —
  generated HTML wrappers are out of scope, as for every other
  area (see the first bullet) — and the `bfcache/` subdirectory
  (tentative `.https.html` / `.https.window.js` suites) and the
  `crashtests/` subdirectory are not vendored either
  (subdirectories other than `resources/`, crash tests; see the
  same policies above). Together with the seven vendored
  `.https.html` files, which are all skipped as
  secure-context-required, this means the area currently
  measures nothing (see the measured results for Issue #946
  below).
- `web-locks/META.yml`, `web-locks/WEB_FEATURES.yml` and
  `web-locks/README.md`: repository metadata / documentation,
  not test content.
- The `quirks/` subdirectories other than `support/`:
  `unitless-length/` and `hashless-hex-color/` (testharness
  suites for two quirks that live only in subdirectories, each
  with its own `support/common.js`), `historical/`,
  `text-decoration-doesnt-propagate-into-tables/` and
  `crashtests/` — subdirectories are outside the vendoring
  policy, as for every other area, and most of their content
  is reftests besides. The `reference/` subdirectory (reftest
  reference pages for the percentage-height and table-cell
  suites) is not vendored either: the reftests that use them
  are skipped, so the harness never reads them.
- `quirks/META.yml`: repository metadata, not test content.
- `compat/idlharness.window.js`: a `.window.js` source (the
  policy above). It is the area's only generated-wrapper
  source; everything else at the compat top level is plain
  HTML and is vendored.
- `compat/resources/COLR-foreground-color-test-font.ttf`:
  the test font of the `webkit-text-stroke-colr-*` reftests.
  Those reftests are skipped (see the measured results for
  Issue #942 below), so the harness never reads the font.
- `compat/META.yml` and `compat/WEB_FEATURES.yml`:
  repository metadata, not test content.
- Almost all of `cors/`: the area's suites are written against
  a WPT server, and most of them are not even `.html` files.
  The 21 top-level `.htm` suites (`basic`, `origin`,
  `credentials-flag`, the `preflight-*` / `redirect-*` /
  `status-*` groups and the rest) are not vendored: the
  harness runs `.html` files only (see the second bullet
  above), and these suites would not become measurable by
  renaming — they build their cross-origin URLs from
  `support.js`, whose `{{ports[...]}}` variables need the
  server's substitution, point at the `www1` / `www2`
  subdomains of the serving host, and read their CORS
  response headers from the wptserve Python handlers under
  `cors/resources/` (`preflight.py`, `cors-makeheader.py`,
  `status.py`, `cors-headers.asis` and friends), none of
  which a file-based harness can serve. `support.js` itself
  is therefore not vendored either (it contains unsubstituted
  `{{...}}` variables and is only loaded by the `.htm`
  suites). The three generated sources
  (`access-control-expose-headers-parsing.window.js`,
  `cors-safelisted-request-header.any.js`,
  `preflight-cache-partitioning.sub.window.js`) are not
  vendored, as for every other area (see the first bullet).
  The `resources/` directory is not vendored: it is the
  server machinery itself (Python handlers and an `.asis`
  header file), two `.sub.html` frame documents whose parent
  suites are skipped or not vendored and which themselves
  need `{{...}}` substitution, one `.html` frame document
  (`remote-xhrer.html`) for the non-vendored
  `remote-origin.htm`, and one JSON data file for a
  `.window.js` suite. The two vendored top-level `.html`
  files are skipped (`wpt-server-substitution` /
  `wpt-server-handler`, see `skippedFiles` in
  `internal/wpttest`), so the area currently measures
  nothing (see the measured results for Issue #941 below).
- `cors/META.yml`, `cors/WEB_FEATURES.yml` and
  `cors/README.md`: repository metadata / documentation,
  not test content.
- Almost all of `cookies/`: unlike the other areas, the
  area's suites live almost entirely in topic
  subdirectories — `attributes/`, `domain/`, `encoding/`,
  `name/`, `ordering/`, `origin-bound-cookies/`,
  `partitioned-cookies/`, `path/`, `prefix/`, `samesite/`,
  `samesite-none-secure/`, `schemeful-same-site/`,
  `secure/`, `size/`, `third-party-cookies/` and `value/`
  hold 78 `.html` suites between them — and subdirectories
  other than `resources/` / `support/` are not vendored, as
  for every other area (see the policies above). Only the
  three top-level suites are vendored. The subdirectory
  suites would not become measurable by vendoring alone:
  the document.cookie parsing groups (`name/`, `value/`,
  `size/`, `encoding/`, most of `attributes/` and the
  `prefix/*document-cookie*` files) all drive their cases
  through `cookies/resources/cookie-test.js`, whose
  `domCookieTest` and `httpCookieTest` both call
  `test_driver.delete_all_cookies()` around every case,
  and the harness has no testdriver at all; the HTTP
  groups (`attributes/` HTTP cases, `domain/`, `secure/`,
  `samesite/`, …) additionally fetch the wptserve Python
  handlers under `cookies/resources/` (`cookie.py`,
  `set.py`, `drop.py`, the `setSameSite*` / `dropSameSite*`
  family, …) so a server has to answer with real
  `Set-Cookie` headers; and a large share are
  `.https.html` (secure context), `.sub.html`
  (`{{...}}` substitution) or cross-site frame suites.
  `cookies/resources/` is therefore not vendored either:
  it is the server machinery itself (Python handlers) plus
  the shared helpers and frame documents of the
  non-vendored suites (`cookie-test.js`,
  `cookie-helper.sub.js`, `testharness-helpers.js`,
  `echo-cookie.html`, `navigate.html`). The seven
  generated sources — the top-level
  `set-and-delete-document-cookie.window.js`,
  `attributes/httponly-overwrite.https.window.js`, the
  three `path/*.https.window.js`,
  `prefix/__host.explicit-path.https.window.js` and
  `value/value-overwrite.https.window.js` — are not
  vendored, as for every other area (see the first
  bullet). Revisit the parsing groups if the harness ever
  gains a testdriver shim covering `delete_all_cookies`
  (that plus subdirectory vendoring would unlock the
  document.cookie parsing surface, which asagao does
  implement); the HTTP groups need the same WPT-server
  equivalent as the cors area (Issue #941).
- `cookies/META.yml`, `cookies/WEB_FEATURES.yml`,
  `cookies/README.md` and `cookies/__init__.py` (and the
  per-subdirectory `WEB_FEATURES.yml` files and
  `domain/*.sub.headers` / `secure/*.headers` server
  configuration): repository metadata / server machinery,
  not test content.
- The generated sources of `webidl/`: the top-level
  `idlharness.any.js` and the eleven sources of
  `webidl/ecmascript-binding/` (six `.any.js`:
  `builtin-function-properties`, `class-string-interface`,
  `class-string-iterator-prototype-object`,
  `global-immutable-prototype`,
  `global-object-implicit-this-value` and
  `no-regexp-special-casing`; five `.window.js`:
  `class-string-named-properties-object`,
  `legacy-factor-function-subclass`,
  `legacy-factory-function-builtin-properties`,
  `observable-array-no-leak-of-internals` and
  `observable-array-ownkeys`) are not vendored —
  generated HTML wrappers are out of scope, as for every
  other area (see the first bullet).
- The two deeper subdirectories of
  `webidl/ecmascript-binding/` are not vendored either
  (subdirectories other than `support/`, as for every
  other area): `es-exceptions/` (the DOMException suites —
  one `.html`, one `.https.html`, one support script and
  six `.any.js` sources) and `legacy-platform-object/`
  (the four legacy platform object [[Get]] / [[Set]] /
  [[DefineOwnProperty]] / [[OwnPropertyKeys]] suites and
  their `helper.js`). Together with the generated sources
  above, 28 of the area's 53 upstream files stay
  unmeasured; revisit if subdirectory vendoring or
  `.any.js` expansion is ever taken up.
- `webidl/META.yml` and `webidl/README.md`: repository
  metadata / documentation, not test content.
- Almost all of `uievents/`: like cookies, the area's
  suites live almost entirely in topic subdirectories —
  `click/`, `constructors/`, `focusevents/`, `interface/`,
  `keyboard/`, `legacy/`, `legacy-domevents-tests/`,
  `mouse/`, `order-of-events/` and `textInput/` hold 118
  of the area's 121 `.html` / `.htm` suites between them —
  and subdirectories other than `resources/` / `support/`
  are not vendored, as for every other area (see the
  policies above). Only the three top-level suites are
  vendored. The subdirectory suites would not become
  measurable by vendoring alone either: the interaction
  groups (`click/`, most of `keyboard/`, `mouse/` and
  `order-of-events/`, the `interface/` keyboard suites)
  drive their cases through testdriver actions
  (`test_driver.send_keys` / pointer actions), and this
  harness has no testdriver at all — the Issue's own
  classification calls the area "A with strong D shades"
  for this reason. Several more are manual tests
  (`key-101en-us-manual.html`, `key-102fr-fr-manual.html`,
  `click-event-manual.htm`, `dblclick-event-manual.htm`,
  `smiley-manual.html`, the focus-events
  `legacy-manual.html`), the `interface/` click suites are
  `.htm` files (the harness runs `.html` only), the
  `mouse/crashtests/` subdirectory is crash tests, and
  `legacy-domevents-tests/` is a frozen historical corpus
  (its `approved/` and `submissions/Microsoft/` suites,
  support XML / image / CSS files included) rather than
  the current UI Events surface. The pure-testharness
  subdirectory groups that need neither testdriver nor a
  human — `constructors/`, `focusevents/`, parts of
  `mouse/` and `textInput/`, `legacy/` — are the natural
  revisit candidates if subdirectory vendoring is ever
  adopted for this area. `uievents/resources/eventrecorder.js`
  is not vendored either: it is the shared event-recording
  helper of the non-vendored subdirectory suites, and no
  vendored suite loads it. The area's one generated source,
  `idlharness.window.js`, is not vendored, as for every
  other area (see the first bullet).
- `uievents/META.yml`, `uievents/README.md` and the
  per-subdirectory `README.md` / `WEB_FEATURES.yml` files:
  repository metadata / documentation, not test content.
- `resize-observer/idlharness.window.js`: a `.window.js`
  source (the policy above); it is the area's only
  generated-wrapper source.
- `resize-observer/svg-with-css-box-002.svg`: a non-HTML
  test document (the harness runs testharness HTML files
  only, see the second bullet above).
- `resize-observer/create-pattern-data-url.js`: the
  module script of the `devicepixel*.html` reftests.
  Those reftests are skipped (see the measured results
  for Issue #937 below), so the harness never reads it
  (same treatment as the compat COLR test font).
- `resize-observer/META.yml` and
  `resize-observer/WEB_FEATURES.yml`: repository
  metadata, not test content.
- The `intersection-observer/v2/` subdirectory (about 50
  suites of the IntersectionObserver V2 visibility
  tracking): a topic subdirectory, which the vendoring
  policy does not take, as for the other areas. The v2
  suites also lean on real occlusion / visibility
  computation that the headless approximation (connected
  targets report as fully intersecting) does not model.
- `intersection-observer/idlharness.window.js`: a
  `.window.js` source (the policy above); it is the
  area's only generated-wrapper source.
- `intersection-observer/META.yml` and
  `intersection-observer/WEB_FEATURES.yml`: repository
  metadata, not test content.
- `sanitizer-api/META.yml` and `WEB_FEATURES.yml`: repository
  metadata, not test content.
- `*.html.headers` files (five under `sanitizer-api/`, two under
  `domparsing/`): wptserve response-header configuration (CSP
  report-only headers for the Trusted Types suites). The
  file-based harness has no server to apply them, so those suites
  run without their CSP headers and their report-only subtests
  fail or never register; they are part of the measured baseline.
- The three `.any.js` sources of `hr-time/` (`basic`,
  `monotonic-clock`, `idlharness`) and its `.window.js` source
  (`window-worker-timeOrigin`): generated HTML wrappers are out
  of scope, as for every other area (see the first bullet). These
  include the `performance.now()` monotonicity and IDL suites,
  which would measure more of the area without a secure context;
  revisit if the harness ever gains `.any.js` expansion.
- The five `hr-time/*.html.headers` files: COOP/COEP headers for
  the cross-origin-isolated suites. Those suites are `.https.html`
  and are skipped as secure-context-required regardless (see
  `skippedFiles` in `internal/wpttest`).
- `hr-time/META.yml` and `hr-time/WEB_FEATURES.yml`: repository
  metadata, not test content (same as sanitizer-api above).
- Almost all of `storage/`: the nine top-level `.any.js`
  sources (six `.https.any.js`: `estimate-indexeddb`,
  `estimate-parallel`, `idlharness`, `permission-query`,
  `persisted`, `storagemanager-estimate`; and three
  `.https.tentative.any.js`: `estimate-usage-details-caches`,
  `estimate-usage-details-indexeddb`,
  `estimate-usage-details`), the five `.window.js` sources
  (`estimate-usage-details-service-workers`
  `.https.tentative.window.js`, `inherited-origin`,
  `opaque-origin`, `storagemanager-persist-persisted-match`
  and `storagemanager-persist`, all `.https.window.js`) and
  the one `.https.worker.js` source (`storagemanager-persist`)
  are not vendored — generated HTML wrappers are out of
  scope, as for every other area (see the first bullet). The
  `buckets/` subdirectory (tentative `.https.any.js` suites,
  its own `resources/` and one `.https.html`) is not vendored
  either (subdirectories other than `resources/`, see the
  same policy above). Together with the four vendored
  top-level `.https.html` files, which are all skipped as
  secure-context-required, this means the area currently
  measures nothing (see the measured results for Issue #947
  below). The non-vendored suites are the ones that would
  measure `navigator.storage` (estimate / persist / persisted
  and the usage-details breakdowns); revisit if the harness
  ever gains a secure context or `.any.js` expansion.
- `storage/META.yml`, `storage/WEB_FEATURES.yml` and
  `storage/README.md` (and the same metadata pair under
  `storage/buckets/`): repository metadata / documentation,
  not test content.
- The rest of `domparsing/` that is not vendored: three
  `.window.js` sources and seven `.xhtml` documents (the two
  policies above), plus `resources/slow.css`. It is referenced by
  vendored stream suites, but it is a WPT-server mechanism —
  `slow.css` only stays pending through a `?pipe=trickle(...)`
  server pipe — so vendoring the bytes would not reproduce their
  behaviour; the suites fail on the unimplemented streaming
  surface regardless (Issue #909).
- The `custom-elements/` and `shadow-dom/` subdirectories
  (`reactions/`, `upgrading/`, `form-associated/`, `registries/`,
  `state/`, `parser/`, `htmlconstructor/`, `declarative/`,
  `focus/`, `focus-navigation/`, `leaktests/`, `reference-target/`,
  `untriaged/` and the rest), their `crashtests/` directories and
  the `.xhtml` / `.svg` documents at their top levels are not
  vendored, for the same reasons as above (subdirectories other
  than `resources/`, crash tests, non-HTML documents). The
  reftests at the shadow-dom top level (and their `-ref.html`
  reference pages) and the custom-elements print reftest *are*
  vendored but are listed in `skippedFiles` as `wpt-reftest` /
  `wpt-reftest-reference`, because this testharness harness
  cannot judge a visual comparison.
- Most of `html/syntax/` (Issue #935): the area has no
  top-level files at all — its suites live in topic
  subdirectories. Following the webidl precedent, eight of
  those subdirectories are vendored as areas of their own
  (see the Contents table). Not vendored:
  - `html/syntax/speculative-parsing/` (270 files): nested
    generated suites (`generated/document-write/`,
    `generated/page-load/`, …) whose `.sub.html` files need
    the WPT server's `{{...}}` substitution and stash
    handlers; sub-subdirectories and server suites are both
    out of scope.
  - `html/syntax/parsing/template/` and
    `html/syntax/parsing/crashtests/`: subdirectories other
    than `resources/` / `support/`, and crash tests.
  - `html/syntax/charset/references/` (the 22 reftest
    reference pages) and `html/syntax/charset/README.md`,
    `html/syntax/parsing/README`,
    `html/syntax/speculative-parsing/README`: the reference
    pages belong to reftests this harness cannot judge, and
    the rest is documentation.
  - The wptserve Python handlers (`charset/*.py`,
    `parsing/resources/chunked-response.py`,
    `xmldecl/support/trickle.py`,
    `speculative-charset/support/*.py`,
    `speculative-parsing/**/*.py`): server programs, not
    test content; the suites that need them are skipped or
    fail as recorded below.
  - The `.headers` companions (in
    `parsing-html-fragments/` and `xmldecl/`): HTTP response
    headers this file-based harness cannot serve. The
    byte-stream suites' encoding premise is exactly such a
    header, which is part of why they measure as they do
    below.
  - `parsing/foster-parenting-moved-table.window.js` and
    `parsing-html-fragments/innerHTML-setter-default-namespace.xhtml`:
    a generated-wrapper source and a non-HTML document, per
    the policies above.
  - `html/syntax/parsing/resources/README.md`: documentation
    for the html5lib data files.
- Most of `html/dom/` (Issue #933): the area's suites
  live in topic subdirectories, so fourteen directories
  are vendored as areas of their own (see the Contents
  table). Not vendored:
  - The `.any.js` / `.window.js` sources
    (`idlharness.any.js`, `self-origin.any.js`,
    `dataset-binding.window.js`,
    `dir-assorted.window.js`, `lang-attribute.window.js`
    and friends): generated-wrapper sources, per the
    first bullet above.
  - The `.xhtml` test documents (eleven in
    `documents/`, the six `document.getElementsByName-*-xhtml.xhtml`
    variants, `document-compatmode-*.xhtml`,
    `template-for.xhtml`): non-HTML documents, per the
    policy above. The one exception is
    `elements/global-attributes/cdata-iframe.xhtml`,
    vendored as the frame document of
    `cdata-dir_auto.html` (the same treatment as the
    `.xml` frame document in `dom/nodes/`).
  - `elements/requirements-relating-to-bidirectional-algorithm-formatting-characters/reference/`
    (the thirteen reftest reference pages): they belong
    to reftests this harness cannot judge.
  - The wptserve Python handlers (`elements/images/image.py`,
    `partial-updates/tentative/resources/chunked-html.py`
    and `delay.py`), the `.headers` companions
    (`document-lastModified.html.headers`, the five
    `the-lang-attribute-*.html.headers`,
    `src-nonce.sub.html.headers`,
    `template-for-nonce-iframe.html.headers`),
    `elements/global-attributes/.htaccess` and the
    `WEB_FEATURES.yml` / `META.yml` metadata: server
    programs, response headers this harness cannot
    serve, and documentation, as with the earlier areas.


- The parts of `html/webappapis/` that are not vendored
  (Issue #934): the two sub-areas whose suites exist only
  as generated-wrapper sources — `atob/` (its only suite
  is `base64.any.js`) and
  `scripting/processing-model-2/integration-with-the-javascript-agent-formalism/`
  (`.any.js` sources plus `.headers` files) — and every
  `.any.js` / `.window.js` / `.worker.js` source elsewhere
  in the area (the bulk of `timers/`, `microtask-queuing/`
  and `opening-the-input-stream/`, the
  `Document-parseHTMLUnsafe-quirks.window.js` source, the
  four error-area `.worker.js` sources, and the rest), for
  the generated-wrapper reason in the first bullet above.
  The `.xhtml` test documents at the topic top levels
  (`document.close-01`, `document.write-01`,
  `document.writeln-01`, `document.open-01` and
  `microtask_before_prepare_the_script_element-02`), the
  one `.htm` manual test (`contextmenu-event-manual.htm`),
  the wptserve Python handlers under
  `opening-the-input-stream/resources/` and
  `unhandled-promise-rejections/support/`, all `.headers`
  files, and the `META.yml` / `WEB_FEATURES.yml` metadata
  are not vendored either (non-HTML documents, server
  handlers and repository metadata, as above). Unlike the
  general subdirectory policy, the topic subdirectories
  of `html/webappapis/` *are* vendored — as independent
  areas, following the `html/syntax` precedent of
  Issue #935 — because the upstream area keeps all of its
  suites in them.
- The parts of `css/css-grid/` that are not vendored
  (Issue #932): the first-level topic subdirectories
  *are* vendored — as independent areas, following the
  `html/syntax` / `html/webappapis` precedent — but the
  directories below them are not, as for every other
  area (subdirectories other than `support/`). That
  leaves out 2,110 `.html` files: the whole nested tree
  of `grid-lanes/` (2,003 files in some forty-five topic
  subdirectories of the tentative grid-lanes / masonry
  feature — 1,029 reftests, 861 reference pages, 102
  testharness files and 9 crashtests among them),
  `alignment/self-baseline/` and
  `alignment/references/` (79), `subgrid/crashtests/`
  (16 crashtests), `grid-model/reference/` (7) and
  `layout-algorithm/references/` (5). The
  `css/css-grid/reference/` directory (34 reference
  pages for the top-level reftests, which are skipped
  anyway) and `css/css-grid/test-plan/` (the CSS Grid
  test-plan document, not a test suite) are not
  vendored either, and neither are the area's
  `META.yml` / `WEB_FEATURES.yml` metadata files.
- `fonts/ahem.css` and the Ahem font it points at:
  some 370 vendored css-grid suites link the
  stylesheet, but font binaries are not committed in
  this repository, so the suites are measured with
  fallback font metrics instead of Ahem's exact
  metrics. Most of the affected suites are check-layout
  suites, which do not collect in this harness in any
  case (see the measured results for Issue #932 below).

- The `css/css-flexbox/` files that are not `.html`:
  32 `.htm`, 148 `.xhtml` and 19 `.xht` suites at the
  top level (and more in the subdirectories). The
  harness runs testharness HTML files only (see the
  second bullet above); most of them are reftests in
  any case. The `css/css-flexbox/reference/` directory
  (72 files) holds reftest reference pages for the
  subdirectory suites, the `interactive/` directory
  (20 files) holds manual tests, and the `crashtests/`
  directory (3 files) is a crashtest directory — none
  of the three is vendored. `css/css-flexbox/META.yml`
  and `WEB_FEATURES.yml` are repository metadata.
- `/fonts/ahem.css` (linked by 18 of the vendored
  testharness suites): the Ahem font stylesheet. It is not
  vendored, so those suites run with the harness's
  default font metrics; their failures are part of
  the measured baseline.
- The `css/css-cascade/` files that are not `.html`:
  the area's one `.xhtml` suite
  (`scope-implicit-004-print.xhtml`, a print reftest)
  and the `.xht` reference page in its `reference/`
  directory. The harness runs testharness HTML files
  only (see the second bullet above); both are
  reftest-side documents in any case.
  `css/css-cascade/META.yml`, `WEB_FEATURES.yml` and
  `parsing/WEB_FEATURES.yml` are repository metadata.
- `/resources/idlharness.js` and
  `/resources/WebIDLParser.js` (loaded by
  `css/css-cascade/idlharness.html`, which also fetches
  the `/interfaces/` IDL files): no area vendors the
  idlharness support scripts, so that one suite is
  skipped instead (`idlharness-not-vendored`).
- The `css/selectors/` files that are not `.html`:
  the `.xml` / `.xhtml` / `.xht` documents (the
  selectors-empty / selectors-namespace reftest pair
  in XML form, the of-type-selectors XHTML reftest,
  the standalone XHTML suites in `i18n/`,
  `invalidation/` and
  `attribute-selectors/attribute-case/`, and
  `historical-xmlid.xht`). The harness runs
  testharness HTML files only (see the second bullet
  above); the reftest-side ones would be skipped in
  any case. `css/selectors/META.yml`,
  `WEB_FEATURES.yml` and the per-directory
  `META.yml` / `WEB_FEATURES.yml` files are
  repository metadata, and the `i18n/README` file is
  documentation.
- The `css/selectors/old-tests/` subtree (295
  files): its suites are the old W3C selector tests
  in `.xml` form (`css3-modsel-*.xml`), with `.xht`
  reference pages under `old-tests/reference/`. The
  harness runs HTML files only, so the subtree is
  not vendored at all.
- The `css/selectors/crashtests/` directory (4
  files) and `css/selectors/invalidation/crashtests/`
  (2 files): crashtest directories, not vendored —
  the same treatment as the css-flexbox crashtests.
  The `*-crash.html` files inside the vendored
  directories do run, as crashtests.
- `css/selectors/media/support/stall-resume.py`:
  the wptserve handler the two `media/` `.sub.html`
  suites and one `invalidation/` `.sub.html` suite
  stream stalled media from; those three suites are
  skipped instead (`wpt-server-substitution`).
- The `css/cssom/` files that are not `.html`:
  the area's `.xhtml` suites (`MediaList2.xhtml`,
  `getComputedStyle-page-rule.xhtml` and the two
  `xml-stylesheet-pi-*.xhtml` documents) and the
  `.window.js` source
  (`cssstyledeclaration-csstext-setter.window.js`,
  whose generated HTML form is what WPT runs). The
  harness runs testharness HTML files only (see the
  second bullet above). `css/cssom/META.yml` and
  `WEB_FEATURES.yml` are repository metadata. The
  `support/xmlss-pi.xhtml` frame document is
  vendored, as a support file. Seven of the vendored
  suites link `/fonts/ahem.css`, which is not
  vendored (see the ahem bullet above), so they run
  with the harness's default font metrics.
- `/resources/idlharness.js` and
  `/resources/WebIDLParser.js` (loaded by
  `css/cssom/idlharness.html`, which also fetches
  the `/interfaces/` IDL files): no area vendors the
  idlharness support scripts, so that one suite is
  skipped instead (`idlharness-not-vendored`) — the
  same treatment as the css-cascade suite above.

## How the harness uses these files

`internal/wpttest` parses each area's `*.html` files with `internal/dom`,
collects their scripts with `scripting.Collect`, and resolves external
script sources from this vendored tree. It also plays the loader for
iframes (Issue #876): an iframe whose `src` resolves into the vendored
tree is marked like a fetched frame (`data-asagao-src` plus the vendored
path), and the session reads the frame document back from the tree, so
suites that read `iframe.contentDocument` test against the real frame
documents (including the XML / XHTML ones under `common/`). The one substitution is
`/resources/testharnessreport.js`: the harness serves a small shim
instead, which calls `setup({ output: false })` (the vendor switch that
disables testharness.js's own HTML result rendering) and registers
`add_result_callback` / `add_completion_callback` handlers that record
subtest results for the harness to read back. The vendored
`testharnessreport.js` itself is kept unmodified for provenance.

`.any.js` and `.window.js` sources run through a generated HTML wrapper
(`internal/wpttest/wrapper.go`, Issue #908) with the same layout as
wptserve's `.any.html` / `.window.html`: the `// META:` lines at the top
of the source become the title, the query variants and the helper
scripts, `.any.js` gets the `self.GLOBAL` object, and the document URL
is the wrapper's. Baseline keys name the source file. Only the window
wrapper is generated: the dedicated-worker run WPT also makes of an
`.any.js` source by default is not measured, and a source whose
`global=` list leaves out `window` is skipped (`no-window-global`).

Each area has its own baseline file in `internal/wpttest`
(`baseline.txt` for traversal, `baseline-nodes.txt`,
`baseline-events.txt`, `baseline-ranges.txt`, `baseline-parsing.txt`,
`baseline-collections.txt`, `baseline-lists.txt`,
`baseline-abort.txt`, `baseline-sanitizer.txt`,
`baseline-custom-elements.txt`, `baseline-shadow-dom.txt`,
`baseline-console.txt` / `baseline-hr-time.txt` /
`baseline-web-locks.txt` /
`baseline-storage.txt` / `baseline-quirks.txt` /
`baseline-compat.txt` / `baseline-cors.txt` /
`baseline-cookies.txt` /
`baseline-webidl.txt` / `baseline-webidl-binding.txt` /
`baseline-uievents.txt` / `baseline-resize-observer.txt` /
`baseline-intersection-observer.txt` and the twenty-three
`baseline-html-webappapis-*.txt` files and the nine
`baseline-css-selectors*.txt` files and
`baseline-observable.txt` and the nine
`baseline-encoding*.txt` files) and its own summary line, so the areas' pass
rates stay visible separately. Files the harness does not run at all
are listed in `skippedFiles` in `wpt_test.go` with a reason (testdriver
trusted input, secure-context `.https.html`, WPT server `{{...}}`
template substitution, cross-realm iframes).

## Measured results (2026-12-21, Issue #864)

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| dom/traversal | 1,598 | 3 | 1,595 | 0 | 100.0% |
| dom/nodes | 9,457 | 5 | 5,699 | 3,753 | 60.3% |
| dom/events | 562 | 13 | 283 | 266 | 51.5% |

## Measured results (2026-12-24, Issue #900)

The five areas added by Issue #900 were measured and baselined
only; no product code was changed for them.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| dom/ranges | 35,069 | 7 | 29,805 | 5,257 | 85.0% |
| domparsing | 2,462 | 2 | 174 | 2,287 | 7.1% |
| dom/collections | 56 | 0 | 36 | 20 | 64.3% |
| dom/lists | 189 | 0 | 143 | 46 | 75.7% |
| dom/abort | 3 | 0 | 1 | 2 | 33.3% |

Failure clusters (details on Issue #900):

- ranges: 5,211 of the 5,257 failures sit in the generated
  node-pair matrices of `Range-comparePoint.html`,
  `Range-compareBoundaryPoints.html` and `Range-isPointInRange.html`
  and trace back to boundary conditions of those three methods
  (WrongDocumentError for different-root points, validation of the
  `how` argument and of offsets). Seven files always exhaust the
  session memory limit and are skipped as
  `session-resource-limit-always` (see `skippedFiles`).
- parsing: 2,019 of the 2,287 failures are the Sanitizer API and
  streaming parse suites (`stream-*`, `positional-*`, …), which
  asagao does not implement. The classic surface (innerHTML /
  outerHTML / insertAdjacentHTML) mostly passes; the rest is
  DOMParser XML details (82), frameless documents (63),
  `createContextualFragment` (35) and `XMLSerializer` (33).
- collections: HTMLCollection / DOMStringMap platform-object
  property semantics (own property names and indices, iterator,
  prototype).
- lists: 43 of 46 are one cause — `classList` objects do not
  report `[object DOMTokenList]` (no `Symbol.toStringTag`).
- abort: `AbortSignal.timeout` and the `reason` constructor
  details; the bulk of the upstream suite is `.any.js` and not
  vendored (see above).

## Measured results (2026-12-24, Issue #909)

The `sanitizer-api` area was vendored, measured and baselined
only; no product code was changed for it.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| sanitizer-api | 590 | 0 | 166 | 424 | 28.1% |

Failure clusters (details on Issue #909):

- About 160 failures are assertion mismatches in the sanitising
  behaviour itself: the `setHTML` family asagao ships (Issue
  #907) parses without sanitising, so the html5lib testcase
  suites (`sanitizer-basic-filtering`, `sanitizer-parseHTML`,
  `sanitizer-noahs-ark`, `sanitizer-mathml-elements`,
  `sanitizer-processing-instructions`, …) and the `sethtml-*`
  behaviour suites fail on the unsanitised output.
- 110 failures are `Sanitizer is not defined` (the `Sanitizer`
  constructor and its config normalisation are unimplemented),
  concentrated in `sanitizer-config.html` (47 of its 72), and
  most of the 27 `assert_throws` mismatches are the same root
  cause surfacing as the wrong exception type.
- 79 failures are `Object has no member 'parseHTML'` — the safe
  `Document.parseHTML` static is missing (only
  `Document.parseHTMLUnsafe` exists).
- 17 files produce no results at all and sit in the baseline as
  one `no-results` entry each: 13 Trusted Types suites whose top
  level throws `trustedTypes is not defined` before any test
  registers, `sanitizer-javascript-url.html` (`Sanitizer` at top
  level), `sanitizer-custom-elements-constructor.html` (illegal
  constructor at top level), `sanitizer-inert-document.html`
  (waits on an `<img>` error event) and
  `sanitizer-svg-animate.html` (SMIL timing).
- Five subtests are the wrappers of the suites that `fetch()`
  their html5lib testcase data from the vendored `.sub.dat`
  files: `resolveXHRURL` rejects the `file:` scheme by product
  policy (scripts must not read local files), so the fetch
  rejects and the suites behind it (adoption agency, script
  tokenizer, setHTML safety, top-level template/script, and one
  wrapper inside `sethtml-tree-construction.html`) never
  register. Their subtests are therefore not in the total at
  all; the `.sub.dat` bytes are vendored so the gap closes if
  the harness ever gains a served origin. The `{{host}}` markers
  inside the `.sub.dat` files appear on both the input and the
  expected side, so they would compare equal unsubstituted.

The domparsing side of Issue #909 was already vendored and
measured (Issues #900, #907); its remaining baseline of 1,754
decomposes into the streaming parse suites (`stream-*`, 1,391),
the Sanitizer-configured positional methods (`positional-*`,
283), the Trusted Types stream suite (38), the
`external-scripts-async` files that need wptserve (33), and 25
`DOMParser` moretests that belong to Issue #876's frame area,
not to Sanitizer.

The last two groups have since been resolved (Issue #907). The
files listed in `servedFiles` (`internal/wpttest/served.go`) run at
`http://localhost:8000`, where an in-process transport answers
their subresource requests from this tree, with the WPT server's
`{{GET[...]}}` substitution and `trickle(dN)` delay; nothing touches
the network. domparsing now measures 85.7% (total 3,264, pass
2,798, known-fail 466), and what remains is the streaming methods
and the positional methods, none of it in the classic APIs.

Before this expansion, dom/nodes measured 27.9% (2,469 / 8,853) and
dom/events 32.5% (190 / 598) on the same snapshot. The events total
shrank because the `webkit-*` files' shared helper registers fewer,
more specific subtests once the `AnimationEvent` constructor exists.

The remaining known failures cluster into groups that are tracked as
baseline, broadly: the namespace model asagao intentionally does not
have (`createElementNS`, `*NS` accessors, `DOMImplementation.createDocument`),
`DOMParser` plus processing-instruction pseudo-attributes, tests that
need a real browsing context (iframe document loading, document URL /
baseURI, unload), Range completeness, the Attr node model
(`createAttribute` / `getAttributeNode` identity), MutationObserver
record details, and — for events — activation behaviour of synthetic
clicks and dispatch on non-Node EventTargets (MessagePort and
friends).

## Measured results (2026-12-24, Issues #924 / #925)

The two areas added by Issues #924 and #925 were measured and
baselined only; no product code was changed for them.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| custom-elements | 1,064 | 4 | 264 | 796 | 24.9% |
| shadow-dom | 771 | 40 | 76 | 655 | 10.4% |

Failure clusters (details on Issues #924 and #925):

- custom-elements: 295 of the 796 failures are the single
  generated matrix `builtin-coverage.html` — customized built-in
  elements (`is=` / `extends`) are not implemented, so every
  built-in's coverage subtests fail together. ElementInternals is
  the next cluster (about 190 across the role, accessibility and
  behaviours suites; `attachInternals` exists but the internals
  surface does not), then `adoptedCallback` (69, not implemented),
  the dynamic-markup-insertion counter suites (46, including the
  cross-document one), lifecycle-callback ordering in and out of
  shadow and template documents (connected 29, disconnected 29)
  and upgrade semantics (18). Two files were skipped at
  measurement time because they crashed the test process with a
  Go panic in product code (`CustomElementRegistry.html`,
  `attribute-changed-callback.html`; fixed since, see below).
- shadow-dom: 304 of the 655 failures are the single generated
  matrix `attach-shadow-non-html-namespace.html` — attachShadow
  does not throw for non-HTML namespaces (266) and the `ShadowRoot`
  global constructor is not defined (38 of that file; the same
  missing global appears elsewhere). Then geometry across shadow
  boundaries (`elementFromPoint` / `elementsFromPoint` 41 and
  unimplemented, caret and offset suites), `slotchange` timing
  (32 + 11), event retargeting / composed paths (about 80 across
  the event suites), the imperative slot API (`slot.assign()` is
  not implemented, 27, plus the slot suites) and closed-tree slot
  visibility in `slots.html`. One file was skipped at
  measurement time because it crashed the test process with a
  Go panic in product code (`HTMLSlotElement-interface.html`;
  fixed since, see below).

### After the panic fixes (2026-12-24, Issues #924 / #925)

The three panicking files are back in the run: `observedAttributes`
is now converted as a Web IDL `sequence<DOMString>` through
`@@iterator`, and `assignedNodes` / `assignedElements` read the
`flatten` option through a guard for a missing property. Their
genuine failures joined the baselines above.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| custom-elements | 1,123 | 2 | 293 | 828 | 26.1% |
| shadow-dom | 789 | 39 | 84 | 666 | 11.2% |

### After the attachShadow host validation (2026-12-24, Issue #954)

`attachShadow` now lives on `Element.prototype` and validates its
host per the DOM spec's "attach a shadow root" steps: a non-HTML
namespace, a local name that is neither a valid shadow host name
nor a valid custom element name, and an element that already hosts
a shadow root all throw a `NotSupportedError` DOMException.
`ShadowRoot` is a real interface global (its prototype chains to
`DocumentFragment.prototype`) and shadow roots are its instances.
All 304 subtests of `attach-shadow-non-html-namespace.html` pass,
and 11 more across `Element-interface-attachShadow.html`,
`Element-interface-attachShadow-custom-element.html`,
`ShadowRoot-interface.html` and `Node-prototype-cloneNode.html`.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| shadow-dom | 789 | 39 | 399 | 351 | 53.2% |

### After the imperative slot API and slotchange (2026-12-24, Issue #956)

`ShadowRoot.slotAssignment` is implemented: `attachShadow` accepts
`"manual"` (any other value than `"manual"` / `"named"` throws a
`TypeError`), and in manual mode `slot.assign(...nodes)` controls
the distribution — `assignedNodes` / `assignedElements` return the
manually assigned nodes whose parent is the host, in assignment
order, and `assign()` with no arguments clears the assignment.
Distribution for named mode now follows the spec's find-slottables
(first matching slot wins) and find-flattened-slottables (recursive
expansion; a slot outside a shadow tree flattens to nothing).
`slotchange` fires per the DOM "notify mutation observers" model:
a slot's stored assigned nodes are compared whenever its tree's
assignment is recomputed (DOM mutations, `slot` / `name` attribute
changes, `assign()`), fallback content changes signal the slot
directly, and the events are dispatched after the observer
callbacks of the same microtask checkpoint. MutationObserver
delivery was unified into that single notify microtask for this.
The nested-slot cases of `slotchange-event.html` still fail: they
need event dispatch along the flattened tree (the event path of a
slottable goes through its assigned slot), which is not implemented
yet. That file is categorized as `result-order-race` in the harness
for now: its async subtests report in completion order, so the
four remaining failures land on different indexes from run to run
and an indexed baseline entry cannot be stable (the other 28
subtests pass; the file returns to the baseline once the flattened
event path exists and it passes in full). `slotchange.html` now
reports its 17 subtests individually instead of timing out as one
entry, which is why the total grew before this categorization.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| shadow-dom | 771 | 40 | 490 | 241 | 67.0% |

## Measured results (2026-12-30, Issue #944)

The `console` area was vendored, measured and baselined only; no
product code was changed for it.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| console | 6 | 0 | 0 | 6 | 0.0% |

The 0.0% is a harness-infrastructure result, not a verdict on
asagao's console implementation:

- Five of the six vendored files are WebDriver BiDi suites: they
  subscribe to `test_driver.bidi.log.entry_added` and assert on
  the log entries a real browser emits. This file-based harness
  has no testdriver and no BiDi endpoint, so each file's single
  `promise_test` rejects immediately with `ReferenceError:
  test_driver is not defined` and is recorded in the baseline as
  one `fail` entry. They were not put in `skippedFiles`: unlike
  the testdriver files of other areas, there is no runnable
  remainder in this area, and keeping them in the baseline keeps
  the coverage gap visible as a measured number instead of an
  empty area. Revisit if the harness ever gains a BiDi log
  source; the suites would then measure the console output
  formatting itself.
- The sixth file, `console-string-format-specifier-symbol-manual.html`,
  is a manual test (no testharness; a human is expected to read
  the developer console), so it records one `no-results` entry.
  Its script does run in the session (the five expected console
  calls arrive at the session's log callback), but nothing in it
  can be judged automatically here.
- The console semantics that could be measured without BiDi live
  in the area's `.any.js` sources, which are not vendored (see
  "Not vendored" above).

## Measured results (2026-12-30, Issue #945)

The `hr-time` area was vendored, measured and baselined only; no
product code was changed for it. One harness accounting fix came
with it (see the last bullet).

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| hr-time | 9 | 8 | 2 | 7 | 22.2% |

- Eight of the fifteen vendored files are `.https.html` and are
  skipped as `secure-context-required`; several of them also
  assume `crossOriginIsolated` via the COOP/COEP headers in their
  (not vendored) `.headers` files.
- Of the seven files that run, two subtests pass:
  `navigation-start-post-before-unload.html` in full and the
  window-origin subtest of `timeOrigin.html`.
- `clamped-time-origin.html` and `timing-attack.html` fail their
  single subtests because `window.crossOriginIsolated` is not
  defined at all (both assert it equals `false` outside an
  isolated context).
- `performance-tojson.html` fails: `Performance.prototype.toJSON`
  is not implemented.
- The two worker subtests of `timeOrigin.html` fail: `Worker` is
  not defined.
- `test_cross_frame_start.html` records `no-results`: its flow
  (`explicit_done`, a child frame created a second after the
  parent, assertions from the frame's load handler) collects no
  subtest results in this harness.
- `unload-manual.html` records `no-results`: it is a manual test
  (`explicit_timeout`) that waits for a human-driven navigation
  sequence through `resources/unload-a.html` / `unload-b.html` /
  `unload-c.html`, so nothing can be collected automatically.
- The area's first summary line exposed an accounting bug in the
  harness: `finish` subtracted the skipped and resource-limited
  *file* counts from the *subtest* total, which for this area
  (8 skipped files, 9 subtests) printed pass=-6 and
  pass-rate=-600.0%. The summary now counts only collected
  subtests. Other areas' logged pass counts rise by their
  skipped-file counts from the figures recorded above; no area's
  pass-rate goes down, and no baseline comparison is affected.

## Measured results (2026-12-30, Issue #946)

The `web-locks` area was vendored, measured and baselined only;
no product code was changed for it.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| web-locks | 0 | 7 | 0 | 0 | 0.0% |

The 0.0% is not a pass rate at all — no subtest ran, so there is
nothing to divide. It records that the Web Locks surface is
entirely unmeasured by this harness:

- All seven top-level HTML suites are `.https.html` files: WPT
  serves them only over HTTPS, the Web Locks API
  (`navigator.locks`) is a secure-context API, and several suites
  additionally assume a WPT server (cross-origin frame URLs from
  `/common/get-host-info.sub.js`, the service-worker test helpers
  with `{{...}}` substitution, a real `Worker` / `ServiceWorker`).
  They are skipped as `secure-context-required`, with the same
  reason as the `.https.html` files of the other areas. Unlike
  the console BiDi files of Issue #944 they are not kept in the
  baseline as failures: secure-context skipping is the harness's
  established category for `.https.html` files (dom/nodes,
  dom/events, hr-time), and a `fail` entry would claim a verdict
  on files that never ran. The baseline file is therefore empty.
- The rest of the upstream suite cannot be vendored at all yet:
  15 `.https.any.js` sources, one `.any.js` source and one
  `.https.window.js` source need generated HTML wrappers (out of
  scope for every area), and the `bfcache/` and `crashtests/`
  subdirectories are outside the vendoring policy.
- Independently of the harness, asagao does not implement
  `navigator.locks` at all (no `LockManager` in
  `internal/scripting`, listed neither as supported nor in
  `docs/unsupported.md`), so there is currently no Web Locks
  behaviour for a future harness expansion to pass against.
  Implementing the API is a separate issue if it is ever wanted;
  making this area measurable first needs a secure context in
  the harness or `.any.js` expansion (the same blocker as the
  console `.any.js` group of Issue #944).
- Note on the summary line: the harness accounting bug that
  made `finish` subtract the skipped *file* count from the
  *subtest* total (which logged `pass=-7` for this area) was
  fixed with Issue #945 (PR #969, merged into main), so the
  summary now logs `pass=0`, as in the table above. No baseline
  comparison is affected either way (the baseline is empty and
  there are no failures).

## Measured results (2026-12-30, Issue #947)

The `storage` area was vendored, measured and baselined only;
no product code was changed for it.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| storage | 0 | 4 | 0 | 0 | 0.0% |

- All four vendored top-level HTML files are `.https.html`
  and are skipped as `secure-context-required`: the Storage
  API is a secure-context API, and this file-based harness
  has no secure context. The area therefore measures no
  subtests at all yet, and its baseline is empty; the 0.0%
  figure records that the `navigator.storage` surface is
  entirely unmeasured, not a verdict on any implementation
  (asagao's Storage API support itself was not probed by
  this measurement).
- The three partitioned suites
  (`partitioned-estimate-usage-details-*.tentative.https.sub.html`)
  additionally need the WPT server's `{{...}}` substitution
  (get-host-info) and cross-origin helper frames (vendored
  under `storage/resources/` for provenance), and
  `persist-permission-manual.https.html` is a manual test
  that expects a human to grant the persistent-storage
  permission.
- The rest of the upstream suite — the nine top-level
  `.any.js` sources, five `.window.js` sources and one
  `.worker.js` source that carry the actual `estimate()` /
  `persist()` / `persisted()` assertions, plus the whole
  `buckets/` subdirectory — is not vendored (generated
  wrappers and subdirectories; see the not-vendored list
  above). Measuring the Storage API itself first needs a
  secure context or `.any.js` expansion in the harness;
  that is a separate, larger step, not part of this Issue.

## Measured results (2026-12-30, Issue #943)

The `quirks` area was vendored, measured and baselined only;
no product code was changed for it.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| quirks | 75 | 42 | 9 | 66 | 12.0% |

- Most of the area is reftests: 31 of the 55 vendored files
  are `link rel=match` visual comparisons and 11 are their
  reference pages. Both kinds are skipped (`wpt-reftest` /
  `wpt-reftest-reference`), as in the other areas, so the
  measured remainder is the 13 testharness files (two of them
  crashtests, which pass: the session stays responsive).
- The headline result is that **asagao has no quirks mode**:
  `document.compatMode` reports "CSS1Compat" for every
  document, never "BackCompat", and no quirks behaviour is
  applied. Direct evidence: the one synchronous subtest of
  `percentage-height-calculation.html` expects the quirks
  percentage height (184px) and gets the computed height
  "auto"; `tables-inherit-color-from-body-quirk-first-body-removed.html`
  and `class-and-id-matching-after-adoption.html` fail on the
  compatMode value itself; the nine XML-document variants of
  the percentage-height suite fail the same way. Of that
  file's 53 subtests, the other 43 are `promise_test`
  variants that die before asserting with `TypeError: Cannot
  convert undefined or null to object` inside the frame
  plumbing they share with the suites below.
- Five files collect no results at all and sit in the
  baseline as one `no-results` entry each:
  `active-and-hover-manual.html` (a manual test that waits
  for human clicks on :active / :hover boxes) and
  `blocks-ignore-line-height.html`,
  `line-height-calculation.html`,
  `table-cell-nowrap-minimum-width-calculation.html` and
  `table-cell-width-calculation.html`, which all drive three
  iframes through `contentWindow` + `document.open/write/close`
  and start from the window `load` event — a flow this
  harness never completes, so no subtest ever registers.
- `supports.html` fails 4 of its 6 subtests: the quirky
  (hashless) colour and unitless length are not accepted in
  `@supports` evaluation, the sanity check reads an undefined
  computed value, and the `CSS` global (`CSS.supports`) is
  not defined at all.
- Passing today: 4 of 6 subtests of
  `class-and-id-matching-after-adoption.html`, 2 of 6 of
  `supports.html`, the single subtest of
  `table-cell-width-calculation-applies-to.html` (which is
  also why `resources/check-layout-th.js` is now vendored),
  and both crashtests.
- Follow-up candidates, deliberately not done here:
  implementing quirks mode itself (compatMode plus the
  percentage-height / line-height / table-colour quirks) is
  a product feature, not a measurement fix; making the
  iframe `document.write` + load-event flow collect in the
  harness would unblock five files here (and suites in
  other areas that use the same pattern); the `CSS.supports`
  global belongs with the CSSOM work.

## Measured results (2026-12-30, Issue #942)

The `compat` area was vendored, measured and baselined only;
no product code was changed for it.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| compat | 79 | 60 | 8 | 71 | 10.1% |

- Most of the area is reftests: 34 of the 74 vendored files
  are `link rel=match` / `mismatch` visual comparisons and
  26 are their reference pages. Both kinds are skipped
  (`wpt-reftest` / `wpt-reftest-reference`), as in the other
  areas, so the measured remainder is the 14 remaining
  files: 13 testharness suites and one assertion-less file.
- The headline result is that **no `-webkit-` prefixed
  property alias exists on `CSSStyleDeclaration`**: all 51
  subtests of `css-style-declaration-alias-enumeration.html`
  (`webkitAlignContent` through
  `webkitTransitionTimingFunction`) and all 6 of
  `webkit-mask-box-enumeration.html` (`webkitMaskBoxImage*`)
  fail with "found on CSSStyleDeclaration: expected true
  got false". Exposing the prefixed aliases is a product
  feature (the unprefixed properties mostly exist), not a
  measurement fix; it is a follow-up candidate.
- Seven gradient subtests (`webkit-gradient-comma.html`,
  `webkit-gradient-sign.html` and
  `webkit-radial-gradient-radii.html`) die with
  `CSS is not defined`: the `CSS` global (`CSS.supports`
  and friends) is not implemented, the same gap the quirks
  area's `supports.html` records (Issue #943). It belongs
  with the CSSOM work.
- Two subtests fail on a missing `sheet`:
  `webkit-device-pixel-ratio-serialization.html` (4 of 5
  pass; the `CSSMediaRule` serialization subtest) and
  `webkit-scrollbar-parse.html` (`insertRule()` with
  `::-webkit-scrollbar`) both read the `sheet` of an
  element that has none in asagao.
- The single subtest of
  `webkit-box-vertically-centered.html` fails because the
  child of a vertically centered `-webkit-box` is not
  centered (its offset is 0), and the single subtest of
  `webkit-text-fill-color-currentColor.html` reads an
  empty computed colour where `rgb(0, 0, 255)` is
  expected.
- Three files collect no results at all and sit in the
  baseline as one `no-results` entry each:
  `webkit-box-fixed-position-child.html` (no testharness
  and no assertions at all — a crash-test-style file whose
  script only flips a `display` value) and
  `webkit-box-item-shrink-001.html` /
  `webkit-box-item-shrink-002.html`, which drive
  `check-layout-th.js` (`setup({ explicit_done: true })`
  started from the window `load` event), a flow this
  harness never completes — the same pattern as the
  no-results files of the quirks area (Issue #943).
  `resources/check-layout-th.js` is vendored for them.
- Passing today: `historical.html` (3 of 3 — the
  historical non-standard features are indeed absent),
  `webkit-box-removing-triggering-anonymous-merge.html`
  (1 of 1) and 4 of 5 subtests of
  `webkit-device-pixel-ratio-serialization.html`.

## Measured results (2026-12-30, Issue #940)

The `cookies` area was vendored, measured and baselined only;
no product code was changed for it.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| cookies | 3 | 0 | 2 | 1 | 66.7% |

The 66.7% covers only the area's three top-level suites —
the rest of the upstream area lives in topic
subdirectories, which are not vendored (see the
not-vendored notes above), so the figure says nothing
about the subdirectory surface (the document.cookie
parsing groups, the HTTP `Set-Cookie` groups, SameSite,
partitioned cookies, …):

- Passing today: `meta-blocked.html` (a `<meta>`
  set-cookie is indeed ignored) and
  `cookie-enabled-noncookie-frame.html`
  (`navigator.cookieEnabled` reported from a sandboxed
  srcdoc frame through postMessage).
- The one failure is `navigated-away.html`: the suite
  saves an `about:blank` iframe's document, reads its
  `cookie` (which must see the parent document's cookie),
  then navigates the frame away and asserts the saved
  document's cookie is empty. In asagao the saved frame
  document's `document.cookie` comes back undefined, so
  the first read already dies with "Cannot read property
  'indexOf' of undefined or null". The frameless /
  detached-document cookie behaviour is a product-side
  question (the frame sub-session's documents apparently
  do not get a cookie value at all), recorded here as a
  follow-up candidate rather than fixed as part of a
  measurement.
- Follow-up candidates, deliberately not done here: a
  testdriver shim covering `delete_all_cookies` plus
  subdirectory vendoring would unlock the document.cookie
  parsing groups (`name/`, `value/`, `size/`,
  `encoding/`, `attributes/`, the `prefix/`
  document-cookie files), whose shared `cookie-test.js`
  needs nothing else from the server; the HTTP groups
  need the WPT-server equivalent already recorded for
  the cors area (Issue #941).

## Measured results (2026-12-30, Issue #941)

The `cors` area was vendored, measured and baselined only;
no product code was changed for it.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| cors | 0 | 2 | 0 | 0 | 0.0% |

The 0.0% is not a pass rate at all — no subtest ran, so there
is nothing to divide. It records that the CORS surface is
entirely unmeasured by this harness, not a verdict on the
implementation (asagao does implement CORS for fetch / XHR,
including credentials control; that code is simply never
exercised here):

- The area has exactly two top-level `.html` suites, and
  both are WPT-server suites end to end, so both are
  skipped. `image-tainting-in-cross-origin-iframe.sub.html`
  is a `.sub.html` file: its iframe URL is built from
  `{{domains[www1]}}` / `{{ports[http][0]}}` substitution,
  it loads a server-generated image
  (`/images/blue-png-cachable.py`) and posts its verdict
  from a cross-origin frame document that itself needs
  substitution (`wpt-server-substitution`).
  `script-304.html` learns the remote origin from
  `/common/get-host-info.sub.js` (substitution again) and
  loads its cross-origin script from the wptserve Python
  handler `resources/cache-304.py`, whose 304 / revalidation
  behaviour is the thing under test (`wpt-server-handler`).
  The file-based harness provides no server, no
  substitution and no second origin, so — like the
  secure-context files of web-locks / storage — they are
  not kept in the baseline as failures: a `fail` entry
  would claim a verdict on files that never ran. The
  baseline file is therefore empty.
- The bulk of the area cannot be vendored at all yet: the
  21 top-level suites are `.htm` files (the harness runs
  `.html` only), and the three remaining sources are
  `.any.js` / `.window.js` files that need generated HTML
  wrappers. Even the `.htm` group depends on the same
  server machinery (substituted `support.js`, the `www1`
  subdomain, the `resources/*.py` handlers), so no part of
  the area becomes measurable without a WPT-server
  equivalent in the harness: a second origin, `{{...}}`
  substitution and Python-handler-style response control.
  Building that is a separate, larger step, not part of
  this Issue; it would also unblock parts of other areas
  that are skipped as `wpt-server-substitution` /
  `wpt-server-handler` today (dom/nodes, domparsing).

## Measured results (2026-12-30, Issue #939)

The `webidl` area was vendored, measured and baselined
only; no product code was changed for it. The upstream
area keeps almost all of its suites in the one
subdirectory `webidl/ecmascript-binding/`, so — unlike
the other areas, whose suites sit at their directory's
top level — this area is measured as two directories
with two baselines: `webidl/` itself (its only suite is
`current-realm.html`) and `webidl/ecmascript-binding/`
(top level only, plus its `support/` files).

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| webidl | 33 | 0 | 1 | 32 | 3.0% |
| webidl/ecmascript-binding | 116 | 1 | 23 | 93 | 19.8% |
| webidl (combined) | 149 | 1 | 24 | 125 | 16.1% |

- The headline result is the **single-realm binding
  model**. All 32 failures of `current-realm.html` are
  the same assertion: objects an iframe document creates
  (through `createElement`, `createRange`, the
  `DOMImplementation` factories, `fetch`'s `Request` /
  `Response`, canvas, `FontFace.load()`, …) report the
  top-level realm, because frame documents share the
  parent session's prototypes; only one subtest passes.
  The same root cause drives `constructors.html` (11 of
  its failures: a child window's constructor still
  constructs in the parent realm, and NewTarget handling
  across realms differs) and the cross-realm group of
  the binding area (12 failures across
  `invalid-this-value-cross-realm`,
  `global-object-implicit-this-value-cross-realm` and
  `default-toJSON-cross-realm`): brand checks do not
  throw on an incompatible or cross-realm receiver, so
  getters, setters and operations run where the spec
  requires a TypeError.
- The largest binding cluster is **attribute accessor
  descriptors**: `setter-argument.html` fails 17
  subtests and `put-forwards.html` 10, mostly because
  reading the accessor descriptor of an attribute (on
  the prototype or the forwarded target) yields
  `undefined` where the suite expects the getter/setter
  pair, so the [Replaceable] / [PutForwards] /
  [LegacyLenientThis] setter semantics cannot be
  exercised. `put-forwards.html` also shows two missing
  interface globals (`DOMTokenList`,
  `CSSStyleDeclaration` are not defined as globals),
  and `setter-argument.html` three failures on the
  missing `Animation` global.
- `window-named-properties-object.html` fails all 13
  subtests with "Cannot read property 'prototype' of
  undefined": the Window named-properties object's
  prototype chain is not modelled, so every internal
  method probe ([[Get]], [[Set]], [[OwnPropertyKeys]], …)
  dies the same way.
- `sequence-conversion.html` fails 7 subtests: sequence
  conversion does not consult an overridden
  `Symbol.iterator` (on the object, its prototype, or
  `%ArrayIterator%.prototype.next`), a generator is
  rejected by `CanvasRenderingContext2D.setLineDash`,
  and `new URLSearchParams(["key", "value"])` does not
  throw for a non-pair sequence element.
- Smaller clusters: [Replaceable] setter throw/redefine
  semantics (6), the legacy callback interface object
  being a plain object rather than a function (6,
  `legacy-callback-interface-object.html`), iterator
  prototype chains and `@@toStringTag` (5 across
  `iterator-prototype-object.html` and
  `default-iterator-object.html`, e.g. the
  `URLSearchParams` iterator reports "[object Object]"),
  the [AllowResizable] / [AllowShared] argument checks
  of `Response` and `TextEncoder.encodeInto` (2,
  `allow-resizable.html`), and single failures on
  `@@unscopables`' null prototype, an enumerable
  descriptor in interface-object [[Set]], cross-global
  `instanceof`, and the missing `Window` / `Location`
  globals (2 subtests of
  `interface-prototype-constructor-set-receiver.html`).
- The one skipped file is
  `allow-shared.https.html` (`secure-context-required`;
  it also needs `SharedArrayBuffer` via
  `/common/sab.js`). `common/sab.js` itself is vendored
  for `allow-resizable.html`, which does run.
- Passing in full today:
  `attributes-accessors-unique-function-objects.html`,
  `interface-object.html` and
  `iterator-invalidation-foreach.html`.
- Follow-up candidates, deliberately not done here:
  giving frame documents their own realm (the
  current-realm / constructors / cross-realm clusters)
  is the same browsing-context work other areas wait
  on; exposing attribute accessors as prototype
  descriptors, the named-properties object and the
  missing interface globals (`DOMTokenList`,
  `CSSStyleDeclaration`, `Window`, `Location`,
  `Animation`) are binding-layer features, each a
  separate issue if taken up.
## Measured results (2026-12-30, Issue #938)

The `uievents` area was vendored, measured and baselined
only; no product code was changed for it.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| uievents | 11 | 0 | 8 | 3 | 72.7% |

The 72.7% covers only the area's three top-level suites —
the rest of the upstream area lives in topic
subdirectories, which are not vendored (see the
not-vendored notes above), so the figure says nothing
about the subdirectory surface (the click / keyboard /
mouse interaction suites, the constructor suites in
`constructors/`, the legacy corpus, …):

- Passing today: all of `historical.html` (the legacy
  `initWheelEvent` / `initWebKitWheelEvent` are indeed
  absent from `WheelEvent.prototype`) and 6 of the 7
  subtests of `getModifierState.html` — the `ctrlKey` /
  `altKey` dictionary members map onto
  `getModifierState("Control")` / `("Alt")` correctly,
  and unknown modifiers read as false.
- The one `getModifierState.html` failure is its first
  subtest: events constructed with the dictionary member
  `modifierCapsLock: true` still read
  `getModifierState("CapsLock")` as false, for both
  `KeyboardEvent` and `MouseEvent`. The `modifier*`
  dictionary members are apparently not wired into the
  modifier state at all (the false-valued variant passes
  only because false is also the default). Wiring them
  up is a small product-side follow-up candidate,
  recorded here rather than fixed as part of a
  measurement.
- Both subtests of `ui_event_pseudo_target.html` fail:
  `UIEvent.prototype.pseudoTarget` is not implemented
  (the descriptor does not exist, so `MouseEvent` cannot
  inherit it either). Implementing `pseudoTarget` is a
  product feature, likewise a follow-up candidate.
- Follow-up candidates, deliberately not done here:
  subdirectory vendoring for the pure-testharness groups
  (`constructors/`, `focusevents/`, parts of `mouse/`
  and `textInput/`, `legacy/`), which needs no
  testdriver; and a testdriver trusted-input shim, which
  the interaction groups (`click/`, `keyboard/`,
  `order-of-events/`, most of `mouse/`) need before they
  can be measured at all — the same testdriver gap the
  cookies area records (Issue #940).

## Measured results (2026-12-30, Issue #937)

The `resize-observer` area was vendored, measured and
baselined only; no product code was changed for it.
Unlike web-locks / storage / cors, the area's suites are
plain top-level `.html` files, so this is a real
measurement of asagao's ResizeObserver (implemented in
Issue #492, with entries derived from layout geometry;
headless pages report the initial size only).

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| resize-observer | 58 | 7 | 33 | 25 | 56.9% |

- Seven files are skipped: the three reftests
  (`devicepixel.html`, `devicepixel2.html`,
  `iframe-same-origin.html`, all `link rel=match`) and
  their three reference pages (`wpt-reftest` /
  `wpt-reftest-reference`, as for every other area), and
  `observer-in-cross-origin-frame.sub.html`
  (`wpt-server-substitution`: it builds its frame URL
  from `{{hosts[alt][]}}` / `{{ports[http][0]}}` and a
  second origin).
- The failure clusters are all in how the reported
  sizes are computed:
  - **Zoom is not applied** (4 subtests:
    `zoom.html`, `zoom-fractional.html`): contentRect
    offsets come back 0 and device-pixel sizes
    unscaled, because the harness page has no zoom
    model for ResizeObserver entries.
  - **Box-size arithmetic** (6 subtests:
    `observe-011` / `observe-015` report the
    border-box width as content + padding + border
    (108 for a 100px target), `observe-018` expects 40
    and gets 50, `notify.html` test3 expects 20 and
    gets 0, and test6 expects an inline element to
    notify once with 0x0 but gets its laid-out width).
  - **Writing modes** (3 subtests: `observe-012` /
    `observe-013` / `observe-014`): logical and
    physical size properties are not swapped when the
    writing mode changes, so inline/block sizes are
    exchanged.
  - **Scrollbars** (2 subtests: `scrollbars.html`,
    `scrollbars-2.html`): scrollbar sizes are not
    subtracted from the content-box size.
  - **content-box observation semantics** (2 subtests:
    `observe-009` fires for restyles that do not change
    the content-box size, `observe-010` never fires
    for the change it waits on).
  - **Fragments** (3 subtests of `fragments.html`): a
    target split across two fragments is reported as
    one fragment — multi-fragment (column) boxes are
    not modelled.
  - **SVG** (1 subtest of `svg-with-css-box-001.html`):
    observing a `foreignObject` never notifies.
- Four files collect **no results** and are baselined
  as such: `change-layout-in-error.html`,
  `observe-006.html` and `observe-020.html` drive
  their cases through `resources/resizeTestHelper.js`,
  whose step chain advances on ResizeObserver
  notifications chained with `requestAnimationFrame`
  and never completes inside the harness's settle
  window; `observe-007.html` (iframe notifications)
  additionally logs `ResizeTestHelper is not defined`
  from the frame side. These record a harness /
  delivery-timing gap, not a size verdict.
- `callback-cross-realm-report-exception.html` times
  out waiting for the exception report: exception
  reporting across realms is the same single-realm
  limitation the webidl area measured (Issue #939).
- `multiple-observers-with-mutation-crash.html` runs
  as a crashtest (its type flag is `crash`) and passes:
  the session stays responsive.
- Passing in full today include `eventloop.html`,
  `ordering.html`, `calculate-depth-for-node.html`,
  `entry-size-arrays-cached.html`, `svg.html` and the
  observe-001…005 / 008 / 016 / 017 / 019 suites.
- Follow-up candidates, deliberately not done here:
  the size-computation clusters (zoom, box arithmetic,
  writing modes, scrollbars, content-box semantics)
  are product behaviour in the ResizeObserver /
  layout-geometry layer, each a separate issue if
  taken up; the ResizeTestHelper no-results group
  waits on the same notification / animation-frame
  delivery questions as other areas' frame suites.

## Measured results (2026-12-30, Issue #936)

The `intersection-observer` area was vendored, measured
and baselined only; no product code was changed for it.
Unlike web-locks / storage / cors, the area's suites are
plain top-level `.html` files, so this is a real
measurement of asagao's IntersectionObserver (implemented
for Issue #374 in `internal/scripting/intersection_jswani.go`:
the viewer computes entries from layout geometry, while
headless pages report connected targets as fully
intersecting).

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| intersection-observer | 228 | 11 | 80 | 148 | 35.1% |

- Eleven files are skipped: the seven `.sub.html` suites
  (`wpt-server-substitution`: `{{...}}` template
  substitution and a second origin), the one reftest
  (`cross-origin-tall-iframe-rendering.sub.html`,
  `link rel=match`) and its reference page, the bare
  frame host page `observer-in-iframe.html`
  (`wpt-support-file`), and two files that cannot hold a
  stable baseline entry — see the last two bullets.
- The failure clusters (148 subtests over 88 files):
  - **Scroll-margin / root-margin semantics** (34
    subtests): `root-margin-scroll-margin-units.html`
    alone contributes 13. The headless approximation has
    no scroll-margin model, and root-margin adjustments
    do not move the reported rects the way the suites
    expect.
  - **No re-notification and no scroll model** (the
    largest behavioural group): scrolling or restyling a
    target does not produce the follow-up entries the
    suites wait for — 31 failures are of the form
    "entries.length expected N but got 1", and 11 assert
    `isIntersecting` stays true after the target is
    scrolled out of view, because the headless report is
    computed once from the initial layout.
  - **SVG targets** (23 subtests over 12 `svg-*` files):
    geometry for SVG elements (rect / group / image /
    stroke changes, viewBox) is not reported the way
    the suites expect.
  - **Iframe suites whose results never arrive** (12
    files, recorded as `no-results`): `client-rect`,
    `cross-document-root`,
    `document-scrolling-element-root`,
    `fixed-position-iframe-scroll`, `iframe-no-root`
    (both variants),
    `iframe-root-with-overflow-propagation`,
    `img-lazy-loading-not-blocked-by-img-outside-viewport`,
    `offset-iframe-cross-origin`, `scroll-margin-iframe`,
    `scroll-margin-propagation` and `timestamp` run in
    frame sub-sessions whose testharness completion the
    harness does not collect.
  - **WPT-server helpers** (4 subtests plus knock-on
    steps): the `transformed-iframe-*-cross-origin.html`
    suites load `/common/get-host-info.sub.js`, which is
    not vendored, so their first step dies with
    `ReferenceError: get_host_info is not defined` and
    the cross-origin steps then read null entries.
  - **Constructor validation** (8 subtests of
    `observer-exceptions.html`): `assert_throws_dom` /
    `assert_throws_js` cases the current option parsing
    does not reject.
  - The rest is geometry precision: rect components off
    by the page's default margins / offsets
    (`assert_approx_equals` on `intersectionRect` /
    `boundingClientRect`), clip-path and transform
    handling, and threshold bookkeeping.
- `callback-cross-realm-report-exception.html` is
  skipped (`cross-realm-result-race`): two measured runs
  disagreed on the shape of its failure (no results
  collected, or the single subtest timing out in
  `step_wait_func`), so no stable baseline entry exists.
  The underlying gap is cross-realm exception reporting,
  the same single-realm model the webidl area records
  (Issue #939).
- `intersection-ratio-with-fractional-bounds-in-iframe.html`
  is skipped (`frame-session-deadlock`): three measured
  runs completed it (as `no-results`), but a fourth hung
  past the 10-minute go test timeout with the parent
  session blocked in `submitRaw`
  (`internal/scripting/session_jswani.go`) and the frame
  sub-session blocked in the frame bridge
  (`framebridge_jswani.go`). A file that can hang the
  whole suite cannot stay in the baseline; fixing the
  frame round-trip deadlock is a separate-issue
  candidate, recorded here and on Issue #936.
- Follow-up candidates, deliberately not done here:
  the frame round-trip deadlock above; a scroll /
  re-notification model for the headless observer (the
  largest cluster); scroll-margin support; SVG target
  geometry; and vendoring `/common/get-host-info.sub.js`
  together with the second-origin machinery the
  cross-origin suites need (the same WPT-server gap the
  cors area records, Issue #941).


## Measured results (2026-12-30, Issue #935)

The eight `html/syntax/` subdirectories were vendored,
measured and baselined only; no product code was changed
for them. Upstream `html/syntax/` has no top-level files,
so — following the webidl precedent — each subdirectory
is an area of its own. Combined: total 3,241, pass 2,675,
known-fail 566, **82.5%**.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| html/syntax/parsing | 2,600 | 2 | 2,346 | 254 | 90.2% |
| html/syntax/charset | 33 | 23 | 2 | 31 | 6.1% |
| html/syntax/parsing-html-fragments | 27 | 0 | 10 | 17 | 37.0% |
| html/syntax/parsing-xml-fragments | 5 | 0 | 0 | 5 | 0.0% |
| html/syntax/serializing-html-fragments | 376 | 0 | 309 | 67 | 82.2% |
| html/syntax/serializing-xml-fragments | 112 | 0 | 1 | 111 | 0.9% |
| html/syntax/xmldecl | 88 | 0 | 7 | 81 | 8.0% |
| html/syntax/speculative-charset | 0 | 1 | 0 | 0 | 0.0% |

- **parsing (90.2%)** is a real measurement of the HTML
  parser: the adoption-agency, foster-parenting, foreign
  content and template suites largely pass. The known
  failures cluster as:
  - **The html5lib runner suites never load their data**
    (173 of the 254 failures: `html5lib_url.html` 61,
    `html5lib_write.html` 56, `html5lib_write_single.html`
    56): every `.dat` load fails with `unsupported
    XMLHttpRequest scheme "file"`, so these record a
    harness limitation (XHR cannot read `file:` here),
    not a parser verdict. The same suites are covered
    natively by `internal/html5libtest`.
  - **CDATA in foreign-content fragments** (13 subtests
    of `cdata-in-integration-point-fragment.html`):
    `<![CDATA[...]]>` in integration-point contexts is
    dropped or left literal instead of being parsed as
    character data.
  - The ten legacy `foreign_content_*.html` files and
    `DOMContentLoaded-defer-task-order.tentative.html`
    collect **no results** (they drive assertions from
    `window.onload` without testharness) and are baselined
    as such.
  - Two files are skipped: `parser-text-node-coalescing-and-mutations.html`
    (`wpt-server-handler`, chunked-response.py) and
    `custom-element-reparenting-shadow-cycle.html`
    (`native-loop-shadow-cycle`: it hangs the harness —
    see the `skippedFiles` comment; the shadow-cycle
    native loop is a product bug and a follow-up
    candidate, deliberately not fixed here).
- **charset (6.1%)**: 22 of the 35 vendored files are
  reftests and one needs get-host-info substitution, so
  only 12 testharness files run. Of those,
  `with-inheritance.html` fails all 22 subtests (frame
  documents do not inherit the parent encoding — asagao
  decodes everything as UTF-8 and reports
  `document.characterSet` as `"UTF-8"`), the
  `meta-charset-*` / `meta-http-equiv-*` probes fail
  because the declared encoding is never applied, and
  `without-inheritance.html` (a UTF-16LE file) and
  `xhr.html` (its target is a wptserve handler) collect
  no results. This area mostly records that there is no
  encoding-sniffing layer.
- **parsing-html-fragments (37.0%)**: the three
  fragment-parse suites pass in part; the
  `the-input-byte-stream-*` suites fail because their
  premise is an HTTP `Content-Type` charset header (in
  their `.headers` companions) that this harness cannot
  serve, and two of them (003 / 004) are UTF-16 files
  that collect no results.
- **parsing-xml-fragments (0.0%)**: its single suite
  (`innerHTML-already-started.html`, 5 subtests) fails —
  `innerHTML` on an XML document's elements does not
  fragment-parse as XML.
- **serializing-html-fragments (82.2%)**: innerHTML /
  outerHTML serialization is largely right; the failures
  include `<template>` contents serializing as empty
  (`serializing.html`: `<template></template>` with the
  table content dropped), `<noscript>` contents being
  re-escaped (`escaping.html`), and processing
  instruction serialization.
- **serializing-xml-fragments (0.9%)**: its single suite
  fails 111 of 112 subtests — `outerHTML` on HTML
  elements in an XML fragment context does not follow
  the XML serialization rules.
- **xmldecl (8.0%)**: `xmldecl-1.html` and
  `xmldecl-2.html` fail 40 subtests each: the frame
  documents' bogus XML declarations are not treated as
  encoding declarations (the same missing encoding layer
  as charset), so the expected windows-1251 / UTF-16
  decodings never happen.
- **speculative-charset (0 measured)**: its only suite
  is skipped (`wpt-server-handler`).
- Follow-up candidates, deliberately not done here:
  the `shadowConnectedTo` native loop on shadow cycles
  (a hang, so the highest-value find), XHR `file:` reads
  for the html5lib runner suites, an encoding /
  characterSet layer (charset + xmldecl + byte-stream),
  template-content serialization, and XML fragment
  parsing / serialization.

## Measured results (2026-12-31, Issue #934)

The `html/webappapis` area was vendored, measured and
baselined only; no product code was changed for it.
Upstream `html/webappapis/` keeps all of its suites in
topic subdirectories, so — following the `html/syntax`
precedent (Issue #935) — each subdirectory is measured
as an independent area: twenty-three areas, 304 vendored
`.html` suites in total. The combined figure is
total 478 / pass 191 / known-fail 287 / **40.0%**, with
sixteen files skipped (fifteen secure-context
`.https.html` suites and one `.sub.html` suite). Every
area reproduced its baseline exactly on three
consecutive runs.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| html/webappapis/animation-frames | 17 | 0 | 11 | 6 | 64.7% |
| html/webappapis/dynamic-markup-insertion/closing-the-input-stream | 1 | 0 | 0 | 1 | 0.0% |
| html/webappapis/dynamic-markup-insertion/document-write | 103 | 0 | 15 | 88 | 14.6% |
| html/webappapis/dynamic-markup-insertion/document-writeln | 4 | 0 | 4 | 0 | 100.0% |
| html/webappapis/dynamic-markup-insertion/html-unsafe-methods | 55 | 0 | 36 | 19 | 65.5% |
| html/webappapis/dynamic-markup-insertion/opening-the-input-stream | 25 | 1 | 7 | 18 | 28.0% |
| html/webappapis/dynamic-markup-insertion/the-innerhtml-property | 2 | 0 | 1 | 1 | 50.0% |
| html/webappapis/dynamic-markup-insertion/the-outerhtml-property | 2 | 0 | 2 | 0 | 100.0% |
| html/webappapis/events | 2 | 0 | 1 | 1 | 50.0% |
| html/webappapis/microtask-queuing | 1 | 0 | 0 | 1 | 0.0% |
| html/webappapis/scripting | 2 | 0 | 1 | 1 | 50.0% |
| html/webappapis/scripting/event-loops | 10 | 0 | 4 | 6 | 40.0% |
| html/webappapis/scripting/events | 84 | 1 | 39 | 45 | 46.4% |
| html/webappapis/scripting/events/event-handler-processing-algorithm-error | 24 | 0 | 10 | 14 | 41.7% |
| html/webappapis/scripting/processing-model-2 | 51 | 0 | 5 | 46 | 9.8% |
| html/webappapis/scripting/processing-model-2/integration-with-the-javascript-job-queue | 17 | 0 | 14 | 3 | 82.4% |
| html/webappapis/scripting/processing-model-2/unhandled-promise-rejections | 35 | 1 | 24 | 11 | 68.6% |
| html/webappapis/structured-clone | 2 | 0 | 2 | 0 | 100.0% |
| html/webappapis/system-state-and-capabilities/the-navigator-object | 21 | 13 | 9 | 12 | 42.9% |
| html/webappapis/the-windoworworkerglobalscope-mixin | 4 | 0 | 0 | 4 | 0.0% |
| html/webappapis/timers | 10 | 0 | 6 | 4 | 60.0% |
| html/webappapis/update-rendering | 1 | 0 | 0 | 1 | 0.0% |
| html/webappapis/user-prompts | 5 | 0 | 0 | 5 | 0.0% |

- The failure clusters:
  - **The `document.write` / `document.open` model**
    (document-write 88, opening-the-input-stream 18,
    closing-the-input-stream 1): written content is not
    re-parsed and executed the way a browser's input
    stream does it, `document.open` does not reset the
    document URL to `about:blank` (suites read back the
    `file:` URL instead), and 34 subtests across the two
    areas collect no results at all — including the
    numbered `011`–`016` / `047` frame documents of the
    document-write area, which only run as another
    suite's frame content upstream and stand alone here.
  - **Task and script ordering** (processing-model-2
    46): the suites pin down the exact interleaving of
    tasks, microtasks and script evaluation; asagao's
    ordering differs (e.g. an expected
    `["ONE","TWO","THREE"]` comes back reordered), and
    the area's frame suites collect no results.
  - **Event handler content attributes**
    (scripting/events 45, the error sub-area 14): the
    `event-handler-attributes-*` suites for body /
    window / frameset handlers collect no results, the
    compiled handler's function shape differs
    (`function(event){...}` instead of the named
    `function onerror(event, source, lineno, colno,
    error) {...}` form), and `window.onerror` receives
    `undefined` for its fourth argument (colno) where
    the suites expect a number.
  - **Workers are not implemented** (7 subtests report
    `Worker is not defined`): the
    the-windoworworkerglobalscope-mixin area (4) is
    entirely about the worker side of the mixin, and
    worker-spawning steps also fail inside
    structured-clone transfer and promise-rejection
    suites. Issue #934's own scope note records Worker
    support as unimplemented.
  - **User prompts** (5): `alert` / `confirm` /
    `prompt` and `beforeunload` dialog behaviour have
    no headless model here.
  - The rest is spread over event-loop details
    (event-loops 6), timer argument and clamping
    details (timers 4), `navigator` property details
    (12, beyond the thirteen skipped protocol-handler
    suites), and the parseHTMLUnsafe URL / quirks
    details of html-unsafe-methods (19).
- `animation-frames/callback-cross-realm-report-exception.html`
  *is* baselined (as a plain `fail`): unlike the
  same-named files of intersection-observer (Issue
  #936) and resize-observer (Issue #982), its failure
  shape was identical on all three measured runs here.
  It is the same cross-realm exception-reporting family,
  so if it ever starts racing the collection window the
  remedy is the `cross-realm-result-race` skip those
  areas use.
- Not measured at all: `atob/` and
  `scripting/processing-model-2/integration-with-the-javascript-agent-formalism/`
  exist upstream only as `.any.js` sources (see the
  not-vendored list above), and the bulk of `timers/`
  and `microtask-queuing/` is `.any.js` / `.window.js`
  sources too — the vendored HTML suites of those areas
  are the small remainder. Revisit if the harness ever
  gains `.any.js` expansion.
- Follow-up candidates, deliberately not done here:
  the `document.write` / `document.open` input-stream
  model (the largest cluster); event-handler attribute
  compilation and `onerror` argument details; Worker
  support (a product feature, not a harness fix); and
  task-ordering conformance in processing-model-2.

## Measured results (2026-12-31, Issue #933)

The fourteen `html/dom/` directories were vendored,
measured and baselined only; no product code was changed
for them. Upstream `html/dom/` keeps its suites in topic
subdirectories, so — following the webidl / html-syntax
precedent — each directory is an area of its own.
Combined: total 35,613, pass 6,440, known-fail 29,173,
skipped 156 files, **18.1%**.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| html/dom | 33,572 | 8 | 5,661 | 27,911 | 16.9% |
| html/dom/directionality | 0 | 2 | 0 | 0 | 0.0% |
| html/dom/documents/dom-tree-accessors | 237 | 0 | 67 | 170 | 28.3% |
| html/dom/documents/dom-tree-accessors/document.getElementsByName | 27 | 0 | 23 | 4 | 85.2% |
| html/dom/documents/resource-metadata-management | 30 | 0 | 16 | 14 | 53.3% |
| html/dom/elements | 141 | 0 | 132 | 9 | 93.6% |
| html/dom/elements/elements-in-the-dom | 9 | 0 | 9 | 0 | 100.0% |
| html/dom/elements/global-attributes | 252 | 100 | 103 | 149 | 40.9% |
| html/dom/elements/images | 0 | 1 | 0 | 0 | 0.0% |
| html/dom/elements/requirements-relating-to-bidirectional-algorithm-formatting-characters | 0 | 27 | 0 | 0 | 0.0% |
| html/dom/elements/the-innertext-and-outertext-properties | 1,230 | 0 | 390 | 840 | 31.7% |
| html/dom/partial-updates/tentative | 0 | 3 | 0 | 0 | 0.0% |
| html/dom/partial-updates/tentative/fragment | 0 | 15 | 0 | 0 | 0.0% |
| html/dom/render-blocking | 115 | 0 | 39 | 76 | 33.9% |

- **html/dom (16.9%)** is dominated by the reflection
  suites (`reflection-*.html` plus the ARIA reflection
  suites, ~33,000 of the area's subtests). Their
  failures cluster as:
  - **The HTMLElement global reflected attributes are
    not implemented** (~18,300 of the 27,911 failures:
    `dir` 4,352; `title` / `lang` / `inert` /
    `autofocus` / `accessKey` 2,432 each; `tabIndex`
    1,792). The element wrappers define no `title`,
    `lang`, `dir`, `accessKey`, `tabIndex`, `inert` or
    `autofocus` IDL attribute at all (`el.title` is
    `undefined`), so every element × attribute × value
    case in the data tables fails the same way. This is
    the area's largest single follow-up candidate.
  - **Per-interface reflection value mismatches** for
    the attributes that do exist (`align` 760, `width`
    345, `vAlign` 304, `bgColor` 228, `type` 203,
    `compact` 190, …): wrong defaults or conversion
    rules on individual interfaces.
  - **ARIA reflection** (1,749 failures): the
    enumerated ARIA attribute suites fail with the same
    missing-reflection pattern, and
    `aria-element-reflection.html` (22) shows reflected
    element references (`aria-labelledby` IDL) are not
    implemented.
  - Four files are skipped, not baselined:
    `reflection-embedded.html`, `reflection-forms.html`
    and `reflection-text.html`
    (`session-resource-limit-race`) and
    `reflection-original.html`
    (`session-resource-limit-always`). Each runs its
    whole suite as one synchronous `reflection.js` job;
    the four largest sit at the session's per-job time
    / memory limits, and across two runs the time limit
    truncated them at different points, so the
    collected failure set is the limit's artifact (the
    same treatment as `name-validation.html` in
    dom/nodes, Issue #888). The seven smaller
    reflection suites complete well inside the limits
    and are measured normally. Also skipped:
    `idlharness.https.html` and
    `usvstring-reflection.https.html`
    (secure context), `self-origin.sub.html`
    (server substitution) and
    `aria-element-reflection-labelledby.html`
    (testdriver computed label).
- **documents/dom-tree-accessors (28.3%)**:
  `Document.body` fails all 25 subtests (the getter
  does not follow the spec's first body-or-frameset
  child rules — it returns a `<body>` for childless
  and frameset-first documents alike),
  `document.title-05.html` fails 20, the `nameditem-*`
  suites fail ~68 between them (named properties on
  `window` / `document` — supported names, tree order
  and shadowing rules), and `document.images.html`
  fails 9 (collection contents).
- **documents/dom-tree-accessors/document.getElementsByName
  (85.2%)**: four details — liveness of the returned
  collection, foreign-namespace matching, and the
  `null` / `undefined` argument conversion.
- **documents/resource-metadata-management (53.3%)**:
  the tentative `document-promises*` suites (8),
  `document.lastModified` (3: the served date comes
  from a `.headers` companion this harness cannot
  serve, and the format does not match the required
  pattern), and `document.cookie` on a cookie-averse
  document (1: returns `undefined` instead of `""` —
  the same shape as the cookies area's one failure,
  Issue #940).
- **elements (93.6%)**: only
  `name-content-attribute-and-property.html` fails
  (9: the `name` content attribute / property on
  non-form elements).
- **elements/elements-in-the-dom (100.0%)**: all nine
  subtests pass.
- **elements/global-attributes (40.9%)**: 99 of the
  238 vendored files are reftests and one needs
  testdriver key input, so 139 files run. The
  failures are the directionality model
  (`dir-slots-directionality.html` 17,
  `document-dir.html` 3, the `translate-*` suites 8),
  `dataset` details (8: the DOMStringMap prototype
  check and the invalid-name throw), and
  `cdata-dir_auto.html` (the `:dir()` selector is
  unsupported).
- **elements/the-innertext-and-outertext-properties
  (31.7%)**: `innerText` does not follow the
  rendered-text rules — the white-spaces variant
  suite fails 654, `getter.html` 89 (`text-transform`
  is not applied, `display: none` content is
  included), and the two setter suites 79 between
  them.
- **render-blocking (33.9%)**: the `blocking` IDL
  attribute and the render-blocking token model are
  missing (`blocking-idl-attr.html` 6,
  `link-rel-expect-supported.html` 5); the remaining
  failures spread one or two per file across the
  parser-inserted / script-inserted blocking timing
  suites.
- **Five areas measure nothing yet** (every vendored
  file is skipped, so the figures record the gap, not
  a verdict): directionality (a reftest and its
  reference page), the bidi-requirements directory
  (all 27 files are reftests),
  elements/images (its only suite fetches from the
  `image.py` wptserve handler), and the two
  partial-updates areas (their suites stream subject
  documents from the `chunked-html.py` wptserve
  handler; the fragment area's five `.sub.html`
  suites additionally need server substitution).

Follow-up candidates, deliberately not fixed here:
the HTMLElement global reflected attributes (the
~18,000-subtest cluster above), the `Document.body`
child rules, the `innerText` rendered-text rules,
named properties, and the render-blocking `blocking`
attribute.

## Measured results (2026-12-31, Issue #931)

The `css/css-flexbox` area was vendored, measured and
baselined only; no product code was changed for it.
The area is classification **B** in the Issue #931
inventory: most of it is reftests, which this
testharness harness cannot judge. Following the
html/syntax / html/dom precedent, the top level and
the nine suite-holding topic subdirectories are areas
of their own (ten in all). Combined: total 1,826,
pass 256, known-fail 1,570, skipped 1,327 files,
**14.0%**.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| css/css-flexbox | 448 | 1162 | 138 | 310 | 30.8% |
| css/css-flexbox/abspos | 45 | 49 | 9 | 36 | 20.0% |
| css/css-flexbox/alignment | 31 | 13 | 0 | 31 | 0.0% |
| css/css-flexbox/animation | 787 | 0 | 1 | 786 | 0.1% |
| css/css-flexbox/balance | 69 | 61 | 13 | 56 | 18.8% |
| css/css-flexbox/flex-lines | 0 | 8 | 0 | 0 | 0.0% |
| css/css-flexbox/getcomputedstyle | 81 | 0 | 56 | 25 | 69.1% |
| css/css-flexbox/intrinsic-size | 30 | 28 | 6 | 24 | 20.0% |
| css/css-flexbox/order | 0 | 6 | 0 | 0 | 0.0% |
| css/css-flexbox/parsing | 335 | 0 | 33 | 302 | 9.9% |

- **The reftest bulk is skipped, not measured.**
  Of the 1,746 vendored `.html` files, 901 are
  reftests (`wpt-reftest`) and 411 are their
  reference pages (`wpt-reftest-reference`); 15 more
  are old visual / manual suites with neither
  testharness nor a match link (`wpt-manual-test`).
  Only the 393 testharness files and the 26
  `*-crash.html` files run. The vendored `.htm` /
  `.xhtml` / `.xht` suites are not vendored at all
  (see the not-vendored list above).
- **The largest measured cluster is the
  `onload`-driven suites: 185 files collect no
  results at all** (117 in the top-level area, 34 in
  abspos, all 31 running files of alignment, 3 in
  intrinsic-size), each baselined as one
  `no-results` failure. Every one of them drives
  its checks from a `<body onload="checkLayout(…)">`
  (or window load) handler, and the harness session
  never delivers the load event to the page — the
  same phenomenon recorded for quirks (Issue #943).
  The alignment area's 0.0% is entirely this: its
  suites are check-layout geometry suites that
  would measure the baseline-alignment model once
  load delivery exists. Delivering the load event
  in the harness / session is the single largest
  follow-up candidate of this area.
- **Top-level area (30.8%)**: the suites that run
  to completion are mostly check-layout geometry
  suites; 174 of the 189 subtest failures are
  `assert_equals` geometry mismatches (rounding of
  stretched / aligned items, box-sizing cases,
  percentage sizes of form controls), which are the
  real flex layout verdicts of this measurement.
- **animation (0.1%) and parsing (9.9%)**: the
  interpolation / transition suites and the
  parsing-testcommon suites lean on the `CSS`
  global, which is not defined in asagao's
  scripting (616 of the animation failures and 33
  of the parsing failures are exactly `CSS is not
  defined` — the same gap recorded for compat,
  Issue #942). The remaining animation failures are
  interpolation verdicts (`assert_true` on the
  animated value at a progress point), and the
  remaining parsing failures are property
  value-parsing verdicts.
- **balance (18.8%)** is mostly the `flex-flow` /
  `flex-wrap` shorthand and computed-value suites:
  `flex-flow` is one of the two flex features
  `docs/unsupported.md` lists as unimplemented, and
  its suites fail accordingly (the shorthand suite
  fails 9 of 9, `flex-flow-invalid` 6 of 6).
- **getcomputedstyle (69.1%)** is the healthiest
  area: the `flex` shorthand's computed values
  mostly agree; the 25 failures are individual
  property value mismatches.
- **flex-lines and order measure nothing**: every
  vendored file is a reftest or a reference page,
  so both areas record the gap only. (`order` is
  also listed as unimplemented in
  `docs/unsupported.md`; its testharness coverage
  lives in the top-level area's suites.)

Follow-up candidates, deliberately not fixed here:
load-event delivery in the harness / session (the
185-file cluster above), the `CSS` global, and the
`flex-flow` shorthand.

## Measured results (2026-12-31, Issue #932)

The `css/css-grid` area was vendored, measured and
baselined only; no product code was changed for it.
The Issue classifies the area as **B** (most of it
needs a reftest harness), and the numbers bear that
out. Upstream keeps its suites at the top level and
in first-level topic subdirectories, so — following
the `html/syntax` precedent (Issue #935) — the top
level and each first-level subdirectory are measured
as independent areas: thirteen areas, 1,878 vendored
`.html` files in total. The combined figure is
total 4,883 / pass 431 / known-fail 4,452 / **8.8%**,
with 1,173 files skipped (821 reftests, 350 reftest
reference pages and two visual tests without a match
link — see the skip classification in
`internal/wpttest`).

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| css/css-grid | 50 | 95 | 21 | 29 | 42.0% |
| css/css-grid/abspos | 60 | 279 | 2 | 58 | 3.3% |
| css/css-grid/alignment | 321 | 151 | 8 | 313 | 2.5% |
| css/css-grid/animation | 2,092 | 4 | 0 | 2,092 | 0.0% |
| css/css-grid/grid-definition | 217 | 62 | 5 | 212 | 2.3% |
| css/css-grid/grid-items | 73 | 251 | 13 | 60 | 17.8% |
| css/css-grid/grid-lanes | 36 | 17 | 5 | 31 | 13.9% |
| css/css-grid/grid-model | 50 | 69 | 8 | 42 | 16.0% |
| css/css-grid/implicit-grids | 6 | 3 | 0 | 6 | 0.0% |
| css/css-grid/layout-algorithm | 286 | 55 | 10 | 276 | 3.5% |
| css/css-grid/parsing | 1,521 | 0 | 318 | 1,203 | 20.9% |
| css/css-grid/placement | 24 | 18 | 0 | 24 | 0.0% |
| css/css-grid/subgrid | 147 | 169 | 41 | 106 | 27.9% |

- The failure clusters:
  - **The check-layout family never collects** (the
    dominant cluster). `check-layout-th.js` initiates
    its tests from `body.onload` with
    `explicit_done`, and body / window event-handler
    content attributes do not fire in this harness —
    the same gap Issue #934 recorded for the
    `html/webappapis` event-handler suites, and the
    same shape as the quirks table-cell suites, which
    are baselined as no-results for it. Every vendored
    abspos suite (58 files), every placement suite
    (24) and every implicit-grids suite (6) ends as a
    single no-results entry, as do 281 of the 285
    failing alignment files and most failing files of
    grid-items (47 of 51), grid-definition (39 of 52),
    layout-algorithm (47 of 60), grid-model (17 of
    22) and subgrid (17 of 23). Those files' verdicts
    on grid geometry are therefore not measured at
    all; for them the figure records harness coverage,
    as it does for console and web-locks.
  - **The animation suites fail in setup on the
    missing `CSS` global** (2,092 subtests, all 13
    files): `interpolation-testcommon.js` calls
    `CSS.*`, and the `CSS` global is not defined —
    the same absence Issue #942 recorded for compat.
    No interpolation verdict is reached.
  - **parsing is a real measurement of the CSS
    parser** (1,521 subtests, 20.9%): the `grid`
    shorthand does not expand into its longhands
    (setting `style.grid` leaves
    `grid-template-columns` and the rest `""`),
    invalid track-list values are not rejected
    (`grid-template-columns: -10px` / `-5fr` are
    stored instead of dropped), the canonical
    serialization of the longhands that do parse
    differs in places, and a slice of the shorthand
    suites also trips over the missing `CSS` global.
  - The remaining real failures are spread over
    computed-value and serialization details in
    grid-definition, layout-algorithm and subgrid,
    the two grid-lanes computed-style suites for the
    unimplemented `display: grid-lanes` properties
    (31 subtests), and the top level's mixed suites
    (29).
  - Some 370 vendored suites link `/fonts/ahem.css`,
    which is not vendored (see the not-vendored list
    above), so text-metric-sensitive results are
    measured with fallback font metrics. Most of the
    affected suites are check-layout suites, which do
    not collect here in any case.
- Not measured at all: the 2,110 `.html` files of
  the nested subdirectory trees (above all
  `grid-lanes/`' 2,003), the `reference/` pages and
  the `test-plan/` document (see the not-vendored
  list above). Revisit the nested trees if the area
  is ever split further, and the check-layout family
  if body `onload` handlers ever fire here.
- Follow-up candidates, deliberately not done here:
  body / window event-handler content attributes
  (the single largest lever — it would unlock the
  whole check-layout family here and in quirks);
  the `CSS` global (unlocks the animation area and
  parts of parsing); `grid` shorthand expansion and
  track-list value validation in the CSS parser;
  and the grid geometry gaps themselves
  (`docs/unsupported.md` already records that only a
  subset of grid is supported).
- Adding the thirteen areas roughly doubles the
  `just test-wpt` wall time (the alignment area
  alone spends ~3 s of settle wait on each of its
  ~280 never-collecting files), so the recipe's
  `-timeout` went from 30 m to 60 m, as it went from
  10 m to 30 m for Issue #934.
## Measured results (2026-12-31, Issue #930)

The `css/css-cascade` area was vendored, measured and
baselined only; no product code was changed for it.
The area is classification **A (partly B)** in the
Issue #930 inventory: the reftests need a visual
harness, and the testharness remainder runs here.
Following the css-flexbox precedent, the top level
and the one suite-holding subdirectory (`parsing/`)
are areas of their own. Combined: total 584,
pass 131, known-fail 453, skipped 72 files,
**22.4%**.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| css/css-cascade | 526 | 72 | 124 | 402 | 23.6% |
| css/css-cascade/parsing | 58 | 0 | 7 | 51 | 12.1% |

- **The reftest bulk is skipped, not measured.**
  Of the 171 vendored top-level `.html` files, 51 are
  reftests (`wpt-reftest`) and 16 are their reference
  pages (`wpt-reftest-reference`); one more is a
  manual test. Only the 95 testharness files and the
  9 `*-crash.html` files run. Four files sit in their
  own skip categories: `scope-focus` / `scope-hover`
  (testdriver), `idlharness` (support scripts not
  vendored, see the not-vendored list above) and
  `import-mime-type-quirks` (WPT server).
- **The largest measured cluster is @scope: 254 of
  the 402 top-level failures** are in the `scope-*` /
  `at-scope-*` suites. The 43 `at-scope-parsing`
  failures are one cause: the CSSOM `cssText` of a
  group rule serializes as `@scope (.a){}` where the
  spec serialization is `@scope (.a) {\n}` — no space
  before the block and no newline inside it. The
  remaining scope suites fail on @scope semantics
  proper (evaluation, invalidation, style sharing)
  and on the lightweight CSSOM's group-rule surface.
- **The group-rule CSSOM surface is the second
  cluster.** Group rules (`@media` / `@supports` /
  `@layer` / `@scope`) carry no `cssRules` /
  `insertRule` in the CSSOM model, and
  `CSSPositionTryRule` is not defined:
  `declaration-context` fails 28 on exactly that,
  and the `@layer` CSSOM suites (`layer-rules-cssom`,
  `layer-cssom-*`, `layer-media-query`, …) account
  for most of the 55 `layer-*` failures.
- **revert / revert-layer suites fail 33**, and
  `presentational-hints-rollback` 16 (the
  presentational-hints origin interacting with
  `revert` / `revert-layer`).
- **Eight files collect no results at all**, each
  baselined as one `no-results` failure: three of
  the `all-prop` revert suites (`all-prop-revert-layer`,
  `all-prop-revert-noop` and
  `all-prop-revert-layer-noop`; their per-property
  loop over the computed-style enumeration registers
  no tests here),
  `all-prop-initial-xml`, and the @import suites
  `import-conditions`, `layer-import` and
  `layer-statement-before-import`, plus
  `scope-implicit-external`.
- **The parsing area (12.1%)** fails on value
  validation: the `all` shorthand accepts invalid
  values (`all-invalid`, 7), and the @import
  condition suites (`supports-import-parsing` 20,
  `layer-import-parsing` 13, `layer` 11) fail on
  supports / layer condition parsing.

Follow-up candidates, deliberately not fixed here:
the group-rule cssText serialization format, the
group-rule CSSOM surface (`cssRules` / `insertRule`
on group rules, `CSSPositionTryRule`), @scope
semantics, and `all` shorthand value validation.

## Measured results (2026-12-31, Issue #929)

The `css/selectors` area was vendored, measured and
baselined only; no product code was changed for it.
The area is classification **A (partly B)** in the
Issue #929 inventory: the reftests need a visual
harness, and the testharness remainder runs here.
Following the css-grid precedent, the top level and
each first-level subdirectory are areas of their
own; `attribute-selectors/attribute-case` sits one
level deeper and is an area of its own too, while
`old-tests/` is not vendored (its suites are `.xml`
documents). Combined: total 6,047, pass 3,644,
known-fail 2,403, skipped 391 files, **60.3%**.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| css/selectors | 964 | 250 | 384 | 580 | 39.8% |
| css/selectors/attribute-selectors | 11 | 0 | 8 | 3 | 72.7% |
| css/selectors/attribute-selectors/attribute-case | 1,582 | 0 | 401 | 1,181 | 25.3% |
| css/selectors/i18n | 43 | 2 | 38 | 5 | 88.4% |
| css/selectors/invalidation | 2,974 | 104 | 2,792 | 182 | 93.9% |
| css/selectors/media | 16 | 2 | 0 | 16 | 0.0% |
| css/selectors/parsing | 435 | 0 | 0 | 435 | 0.0% |
| css/selectors/query | 12 | 0 | 12 | 0 | 100.0% |
| css/selectors/selectors-4 | 10 | 33 | 9 | 1 | 90.0% |

- **The reftest bulk is skipped, not measured.**
  Of the 385 vendored top-level `.html` files, 137
  are reftests (`wpt-reftest`) and 88 are their
  reference pages (`wpt-reftest-reference`); two
  more are manual tests. The same treatment applies
  in `invalidation/` (60 + 38) and `selectors-4/`
  (29 + 4). Only the testharness files and the
  `*-crash.html` files run.
- **Twenty-eight files are skipped as
  testdriver-trusted-input**: their every collected
  result is the `ReferenceError` for the missing
  `test_driver` (the `active-*` suites, most of the
  `focus-visible-*` suites, and five `invalidation/`
  suites), so they measure nothing here — the same
  treatment as the css-cascade scope-focus /
  scope-hover suites. Suites that only partly use
  test_driver and still collect real results (the
  focus-visible script-focus family among them) are
  measured, with their failures in the baseline.
- **The top level's largest cluster is the
  unimplemented `:heading` pseudo-class**: the
  `heading` suite alone is 182 of the 580 failures
  ("The provided selector is invalid: :heading"),
  with more in the `invalidation/` `:has()` heading
  suites (53). Next come the focus-visible family
  (142: mostly results driven by the missing
  `test_driver`, with the CSSOM sheet-rule failure
  below at the head of each file), the class-prefix
  tentative suites (about 62), the `:dir()` suites
  (47) and the `featureless` suites (31).
- **Invalidation is the strong area (93.9%)**: the
  `:has()` / class / attribute invalidation suites
  mostly pass. Its failures concentrate in the
  `:heading`-in-`:has()` suites above, the
  `:host`-with-`:has()` shadow suites (32) and
  `has-with-nesting-parent-containing-complex` (18).
  One file (`has-complexity.html`) fires the job
  memory limit and is excluded from the comparison
  under load, as designed (Issue #888).
- **Attribute-case (25.3%) turns on two generated
  suites**: `semantics` (778 of the 1,181 failures)
  and `syntax` (333) build selector strings that
  carry CSS comments (`[foo='BAR'] /* sanity check
  */`); the selector parser rejects them in
  `querySelector` ("The provided selector is
  invalid") and the in-document variant errors with
  "Cannot convert undefined or null to object". The
  quirks-mode and XML frame documents of the same
  suites are where the remaining failures sit.
- **Parsing records 0.0%**: the suites run through
  the shared `parsing-testcommon` helper against the
  lightweight CSSOM — valid selectors record no rule
  on the helper's sheet ("Sheet should have 1 rule
  expected 1 but got 0") and invalid ones do not
  throw in `insertRule` (84 `assert_throws_dom`
  failures). The same CSSOM gap recorded for
  css-cascade.
- **Media records 0.0%**: the five running suites
  test the media playback / sound-state
  pseudo-classes (`:playing`, `:paused`, `:seeking`,
  `:muted`, `:volume-locked` and friends), which are
  not implemented; the area's
  two `.sub.html` suites are skipped as WPT-server
  suites (see the not-vendored list above).
- **Query is 100.0%** once its shared helper
  (`css/support/query-testcommon.js`) is vendored;
  `:is()` / `:where()` querying itself is complete
  here. The i18n area (88.4%) fails only in the
  `:lang()` shadow-boundary and `:dir()` corners.

Follow-up candidates, deliberately not fixed here:
the `:heading` pseudo-class, comment handling in
the selector parser (attribute-case), CSSOM rule
visibility and `insertRule` validation (parsing),
the media loading / playback pseudo-classes, and
`:dir()` matching.

## Measured results (2026-12-31, Issue #928)

The `css/cssom` area was vendored, measured and
baselined only; no product code was changed for it.
The area is classification **A** in the Issue #928
inventory. The upper `cssom/` directory holds no
test files upstream, so the area is `css/cssom`
alone, measured as one area: total 1,232, pass 360,
known-fail 872, skipped 24 files, **29.2%**.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| css/cssom | 1,232 | 24 | 360 | 872 | 29.2% |

- **The reftest bulk is small here.** Of the 313
  vendored top-level `.html` files, 12 are reftests
  (`wpt-reftest`) and 9 are their reference pages
  (`wpt-reftest-reference`); two `.sub.html` suites
  need the WPT server (`wpt-server-substitution`)
  and `idlharness.html` is skipped
  (`idlharness-not-vendored`). The remaining 270
  testharness files and the area's 19 `*-crash.html`
  files (run as crashtests) are measured.
- **The undefined `CSS` global** fails 44 subtests
  outright (`CSS.supports`, `CSS.escape`, the
  namespace-object suites) — the same gap recorded
  for compat and the css-grid animation suites.
  More suites fail in their setup on undefined
  rule-interface constructors (`CSSConditionRule`,
  `CSSMediaRule`, `CSSPageRule`, ...).
- **The `<style>` element glue is the largest
  cluster.** Suites that build a style element and
  read its rules back fail in two shapes: 77
  subtests read `firstChild` of undefined (the
  selectorSerialize family and its kin, which set
  `style_element.firstChild.data`), and whole
  families collect no results at all because the
  element's `sheet` is undefined when their setup
  reads it (the insertRule no-index suites,
  CSSStyleRule, the selectorText setters,
  cssimportrule and the font-face suites). The
  `@import` suites that do collect fail on the
  import rule's `styleSheet` / `parentStyleSheet`
  being undefined.
- **Constructable stylesheets** (24 failures in
  CSSStyleSheet-constructable alone, more in the
  StyleSheetList-constructable and
  adoptedstylesheets suites): a constructed sheet's
  `title` is undefined instead of null, and
  adoptedStyleSheets are not applied to the layout,
  as the Issue's own survey recorded.
- **Serialization corners**: namespaced type
  selectors (60 failures, the area's largest single
  file), shorthand / all-shorthand serialization,
  and the cssText newline rule for @font-face /
  @counter-style rules.
- **getComputedStyle**: the pseudo-element suites
  (49 failures over two files) have no pseudo
  support to measure against, and the resolved-value
  suites (min-size auto clamping and kin) record
  the lightweight cascade's limits (#525).
- **Thirty-two files collect no results** and are
  baselined as such. Seven are the getComputedStyle
  insets suites, whose shared helper
  (`support/getComputedStyle-insets.js`) is an ES
  module: the module loader rejects the `file:`
  scheme, so no subtest ever registers. The rest
  are the `sheet`-undefined families above and the
  HTMLLinkElement-disabled suites whose link
  loading never completes here.

Follow-up candidates, deliberately not fixed here:
the `CSS` global, the `<style>` element's
sheet / firstChild glue, constructable stylesheet
application and `title`, namespaced selector
serialization, pseudo-element getComputedStyle, and
ES-module support files in the harness.

## Measured results (2027-01-02, Issue #908)

The `dom/observable` area was vendored, measured and baselined only; no
product code was changed for it. All its suites are in `tentative/`,
and 28 of the 31 are `.any.js` / `.window.js` sources, run in a window
through the generated wrappers described above.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| dom/observable | 247 | 3 | 0 | 247 | 0.0% |

- **Every failure is the missing API.** `Observable`, `Subscriber` and
  `EventTarget.prototype.when()` are not implemented: 230 subtests stop
  at `Observable is not defined`, 6 at the missing `when` method, 7 at
  the suites' own `assert_implements` checks, and the other 4 are
  assertions that see one of those errors instead of the expected
  result. All 28 files complete and report all their subtests.
- **Skipped (3 files)**: `observable-event-target-incumbent.html` and
  `observable-from-iterable-abort-incumbent.html` build a cross-origin
  frame URL from `/common/get-host-info.sub.js` at the top level
  (`wpt-server-substitution`), and `idlharness.html` needs the
  idlharness support scripts (`idlharness-not-vendored`).

## Measured results (2027-01-02, Issue #1011)

The Observable API was implemented and the `dom/observable` baseline
re-recorded; the suites and skips are those of Issue #908 above.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| dom/observable | 247 | 3 | 230 | 17 | 93.1% |

The same change makes the default abort reason a `DOMException`, which
fixes `reason-constructor.html` in `dom/abort` (now 2 of 3).

The remaining failures are limits outside the API itself:

- **Blank frames share the parent's realm (12)**: a blank `iframe` a
  script inserts has no session of its own, so `contentWindow.eval` runs
  in the parent, where `window.frameElement` is null, and its
  `Observable` is the parent's. These are 3 subtests of
  `observable-constructor.window.js`, all 4 of
  `observable-event-target-window-realm.window.js`, 1 of
  `observable-forEach.window.js`, and 2 each of
  `observable-from.window.js` and `observable-takeUntil.window.js`. Some
  other detached-document subtests pass without the frame ever being
  detached; `TestObservableAcrossFrames` in `internal/scripting` covers
  the behaviour with a frame that has its own realm.
- **`queueMicrotask` is a separate queue (3)**: its callbacks run after
  all pending promise reactions (Issue #365), so the interleaving that
  `observable-forEach.any.js` #4 and `observable-from.any.js` #36 and
  #41 check is not reproduced.
- **No `unhandledrejection` event (2)**: `observable-from.any.js` #40
  and #45 wait for it.

## Measured results (2027-01-03, Issue #913)

The `encoding` area was vendored, measured and baselined only; no
product code was changed for it.

| Area | total | skipped | pass | known-fail | pass-rate |
|---|---|---|---|---|---|
| encoding | 11,736 | 8 | 3,708 | 8,028 | 31.6% |
| encoding/streams | 120 | 0 | 1 | 119 | 0.8% |
| encoding/legacy-mb-japanese/euc-jp | 48,079 | 4 | 0 | 48,079 | 0.0% |
| encoding/legacy-mb-japanese/iso-2022-jp | 47,279 | 3 | 0 | 47,279 | 0.0% |
| encoding/legacy-mb-japanese/shift_jis | 52,084 | 9 | 0 | 52,084 | 0.0% |
| encoding/legacy-mb-korean/euc-kr | 52,875 | 11 | 0 | 52,875 | 0.0% |
| encoding/legacy-mb-schinese/gb18030 | 529 | 0 | 1 | 528 | 0.2% |
| encoding/legacy-mb-schinese/gbk | 131 | 0 | 1 | 130 | 0.8% |
| encoding/legacy-mb-tchinese/big5 | 52,320 | 7 | 94 | 52,226 | 0.2% |

The legacy suites have one subtest per code point and a copy per label,
so a few causes make up nearly all of the count:

- **`<body onload="...">` in the markup does not run (Issue #1013)**:
  the decode suites start from it, so all 34 `*-decode*.html` files
  collect no results and count as one failure each (the number of their
  subtests is unknown until they run), as does
  `remove-only-one-bom.html`.
- **URL queries and form submissions are not encoded in the document's
  encoding (Issue #1016)**: the `*-encode-href*.html` and
  `*-encode-form*.html` suites and the top-level `*-encoder.html` ones.
  The form suites stop after the first submission, so they report only
  the first 800 subtests of each file. `document.characterSet` also
  ignores the BOM and the parent document's encoding.
- **`TextDecoder` supports few labels and differs from the standard in
  error, BOM and end-of-stream handling (Issue #1014)**: most failures
  of the top-level area, and the gb18030 and gbk decoders.
- **`TextDecoderStream` / `TextEncoderStream` are missing (Issue
  #1015)**: nearly all of `encoding/streams`.
- **No WPT server**: `json-document-utf8.html`,
  `single-byte-decoder-iframe.window.js`, `unsupported-labels.window.js`
  and the XMLHttpRequest half of
  `single-byte-decoder.any.js` load `.py` handlers.
- **Skipped (42 files)**: the `eof-*.html` reftests and their references,
  and the `*_chars*.html` / `*_errors.html` frame documents.

These suites have over a thousand query variants. Those of the decode
and encode-form suites run eight at a time (`variantsAtOnce` in
`wpt_test.go`), as they mostly wait for frames; the area takes about ten
minutes. Its baselines write consecutive indexes as a range
(`#0-799 fail`).

## Updating

1. Fetch the files above from the new pinned WPT commit.
2. Update the snapshot commit in this README.
3. Run `just test-wpt`, review the baseline differences, and update the
   area baselines (`UPDATE_BASELINE=1 just test-wpt` regenerates them)
   for the changes that are understood.
