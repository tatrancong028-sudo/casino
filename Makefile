.PHONY: test run initdata tidy admin web miniapp up

test:
	$(MAKE) -C backend test

run:
	$(MAKE) -C backend run

initdata:
	$(MAKE) -C backend initdata

tidy:
	$(MAKE) -C backend tidy

up:
	docker compose up -d postgres redis

admin:
	npm run dev -w admin

web:
	npm run dev -w web

miniapp:
	npm run dev -w miniapp
