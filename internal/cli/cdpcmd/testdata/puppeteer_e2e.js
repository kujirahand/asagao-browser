// E2E for Issue #652: puppeteer-core connect -> newPage -> goto -> evaluate.
// Usage: node puppeteer_e2e.js <webSocketDebuggerUrl> <fixtureURL>
const puppeteer = require('puppeteer-core');

(async () => {
  const ws = process.argv[2];
  const fixtureURL = process.argv[3];
  if (!ws || !fixtureURL) {
    console.error('usage: node puppeteer_e2e.js <webSocketDebuggerUrl> <fixtureURL>');
    process.exit(2);
  }

  try {
    const browser = await puppeteer.connect({ browserWSEndpoint: ws });
    const page = await browser.newPage();

    await page.goto(fixtureURL, { waitUntil: 'load', timeout: 20000 });

    const title = await page.title();
    const heading = await page.evaluate(() => document.querySelector('#h').textContent);
    const bodyText = await page.evaluate(() => document.body.innerText);

    console.log('title=' + title);
    console.log('heading=' + heading);
    console.log('bodyText-has-fixture=' + bodyText.includes('fixture-text-652'));

    if (title !== 'Asagao Fixture 652' || heading !== 'Hello CDP' || !bodyText.includes('fixture-text-652')) {
      console.log('PUPPETEER E2E FAIL');
      process.exit(1);
    }

    await browser.disconnect();
    console.log('PUPPETEER E2E PASS');
    process.exit(0);
  } catch (e) {
    console.log('PUPPETEER E2E FAIL: ' + (e && e.message ? e.message : e));
    process.exit(1);
  }
})();
