// login.js — log in through a form with user/pass fields and print
// the welcome message of the page it lands on.
//
// usage: gao run examples/drive/login.js <login page URL>
//
// The page is expected to have a form with name="user" and
// name="pass" inputs and a submit button, and to land on a page
// whose URL contains "/home" with a .welcome element.
//
// Since Issue #305 the driver API is promise-based: every method
// runs when called and returns a promise, so use await throughout
// (top-level await works in gao run scripts).
const url = asagao.args[0];

await driver.get(url);
console.log(await driver.getTitle());

const user = await driver.findElement(By.name("user"));
await user.sendKeys("alice");
const pass = await driver.findElement(By.name("pass"));
await pass.sendKeys("s3cret");
const button = await driver.findElement(By.css("button[type=submit]"));
await button.click();
// click() returns after the navigation it caused has loaded.

await driver.wait(until.urlContains("/home"), 5000);
const welcome = await driver.wait(until.elementLocated(By.css(".welcome")), 5000);
console.log(await welcome.getText());

const items = await driver.executeScript("return document.querySelectorAll('li').length");
console.log("items:", items);

await driver.quit();
