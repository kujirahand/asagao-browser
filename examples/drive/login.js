// login.js — log in through a form with user/pass fields and print
// the welcome message of the page it lands on.
//
// usage: gao run examples/drive/login.js <login page URL>
//
// The page is expected to have a form with name="user" and
// name="pass" inputs and a submit button, and to land on a page
// whose URL contains "/home" with a .welcome element.
const url = asagao.args[0];

driver.get(url);
console.log(driver.getTitle());

driver.findElement(By.name("user")).sendKeys("alice");
driver.findElement(By.name("pass")).sendKeys("s3cret");
driver.findElement(By.css("button[type=submit]")).click();
// click() returns after the navigation it caused has loaded.

driver.wait(until.urlContains("/home"), 5000);
const welcome = driver.wait(until.elementLocated(By.css(".welcome")), 5000);
console.log(welcome.getText());

const items = driver.executeScript("return document.querySelectorAll('li').length");
console.log("items:", items);

driver.quit();
