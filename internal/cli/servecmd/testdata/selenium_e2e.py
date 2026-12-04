# Real-client E2E for "gao serve": drives the server with the
# stock Python selenium package, the way a user would. Run by
# TestPythonSeleniumE2E when python3 and the package are
# available; skipped otherwise.
#
# Usage: selenium_e2e.py <webdriver-url> <site-base-url>
# The webdriver URL carries the access token as the /wd/<token>
# path prefix, because the selenium remote connection cannot add
# an Authorization header to its requests.
import sys

from selenium import webdriver
from selenium.webdriver.common.by import By
from selenium.webdriver.support import expected_conditions as EC
from selenium.webdriver.support.ui import WebDriverWait


def main() -> int:
    server_url, site = sys.argv[1], sys.argv[2]
    options = webdriver.ChromeOptions()
    driver = webdriver.Remote(command_executor=server_url, options=options)
    try:
        driver.get(site + "/login.html")
        assert driver.title == "Login", driver.title
        driver.find_element(By.NAME, "user").send_keys("alice")
        driver.find_element(By.NAME, "pass").send_keys("s3cret")
        driver.find_element(By.CSS_SELECTOR, "button[type=submit]").click()
        WebDriverWait(driver, 10).until(EC.url_contains("/home"))
        welcome = driver.find_element(By.CSS_SELECTOR, ".welcome")
        assert welcome.text == "ようこそ alice さん", welcome.text
        count = driver.execute_script(
            "return document.querySelectorAll('li').length")
        assert count == 3, count
        print("SELENIUM_PY_E2E_OK")
        return 0
    finally:
        driver.quit()


if __name__ == "__main__":
    sys.exit(main())
