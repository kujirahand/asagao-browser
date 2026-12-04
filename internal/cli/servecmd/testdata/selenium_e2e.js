// Real-client E2E for "gao serve": drives the server with the
// stock selenium-webdriver (Node.js) package, the way a user
// would. Run by TestNodeSeleniumE2E when Node.js and the package
// are available; skipped otherwise.
//
// Usage: node selenium_e2e.js <webdriver-url> <site-base-url>
// The webdriver URL carries the access token as the /wd/<token>
// path prefix, because selenium-webdriver cannot add an
// Authorization header to its remote requests.
const { Builder, By, until } = require('selenium-webdriver');

async function main() {
  const serverUrl = process.argv[2];
  const site = process.argv[3];
  const driver = await new Builder()
    .usingServer(serverUrl)
    .withCapabilities({ browserName: 'asagao' })
    .build();
  try {
    await driver.get(site + '/login.html');
    const title = await driver.getTitle();
    if (title !== 'Login') throw new Error('title = ' + title);

    await driver.findElement(By.name('user')).sendKeys('alice');
    await driver.findElement(By.name('pass')).sendKeys('s3cret');
    await driver.findElement(By.css('button[type=submit]')).click();

    await driver.wait(until.urlContains('/home'), 10000);
    const welcome = await driver.findElement(By.css('.welcome'));
    const text = await welcome.getText();
    if (text !== 'ようこそ alice さん') {
      throw new Error('welcome = ' + text);
    }
    const count = await driver.executeScript(
      "return document.querySelectorAll('li').length");
    if (count !== 3) throw new Error('li count = ' + count);
    console.log('SELENIUM_E2E_OK');
  } finally {
    await driver.quit();
  }
}

main().catch((e) => {
  console.error('SELENIUM_E2E_FAIL', e && e.message ? e.message : e);
  process.exit(1);
});
