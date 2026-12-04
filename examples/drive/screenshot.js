// screenshot.js — open a page and save a PNG screenshot of it.
//
// usage: gao run examples/drive/screenshot.js <URL> [output.png]
const url = asagao.args[0];
const out = asagao.args[1] || "page.png";

await driver.get(url);
await driver.saveScreenshot(out);
console.log("saved " + out + " (" + (await driver.getTitle()) + ")");

await driver.quit();
