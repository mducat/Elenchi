import { readFileSync } from 'node:fs';
import { expect, test } from '@playwright/test';
import { api, handle, newDebate, pageAs } from './helpers';

const trial = JSON.parse(readFileSync('../backend/internal/calc/testdata/cases.json', 'utf8'));
const camp = trial.versions.find((v: { name: string }) => v.name === 'nombre v0');

test('a visitor follows a figure to its source, criticises it, and its author answers', async ({ browser, request }) => {
	const [ana, ben, zoe] = [handle('ana'), handle('ben'), handle('zoe')];
	const debate = await newDebate(request, ana, { language: 'fr' });
	await api(request, ana, 'POST', `/debates/${debate.id}/calculation`, trial.model);
	await api(request, ben, 'POST', `/debates/${debate.id}/calculation/versions`, { name: 'Nombre', answer: camp.answer, changes: camp.changes });

	const page = await pageAs(browser, zoe, 'fr');
	const broken: Error[] = [];
	page.on('pageerror', (e) => broken.push(e));
	await page.goto(`/debates/${debate.id}`);
	await page.getByRole('link', { name: 'L’inspecter ou le critiquer' }).click();
	const versions = page.getByRole('group', { name: 'Versions du calcul' });
	await expect(versions.getByRole('button', { name: /Calcul commun/ })).toContainText('4,98 millions');
	await versions.getByRole('button', { name: /Nombre/ }).click();
	await expect(versions.getByRole('button', { name: /Nombre/ })).toContainText('2,56 millions');

	// From a formula down to a value, its range and its page.
	await page.getByText('Tout le calcul, ligne par ligne').click();
	const point = page.getByRole('region', { name: 'Comment c’est calculé' });
	await page.getByRole('table').getByRole('button', { name: 'Patients par médecin traitant', exact: true }).click();
	await expect(point).toContainText('Modifié par cette version');
	await point.locator('.formula').getByRole('button', { name: 'Patients suivis en plus par un médecin qui a un assistant' }).first().click();
	await expect(point.getByRole('link', { name: 'Ouvrir la page' })).toHaveAttribute('href', /caducee/);
	await point.getByRole('slider').fill('0.05');
	await expect(point.locator('.effect').first()).toContainText('2,56 millions →');
	await point.getByText('Critiquer ce point').click();
	await point.getByLabel('Pourquoi ?').fill('L’étude ne suit que des volontaires');
	await point.getByRole('button', { name: 'Envoyer la critique' }).click();
	await expect(point.getByRole('heading', { name: `${zoe} conteste ce point` })).toBeVisible();
	await expect(versions.getByRole('button', { name: /Nombre/ })).toContainText('2,56 millions'); // nothing changed yet

	const author = await pageAs(browser, ben, 'fr');
	await author.goto(`/debates/${debate.id}/calculation?version=${(await api(request, ben, 'GET', `/debates/${debate.id}/calculation`)).versions[0].id}`);
	await author.getByRole('button', { name: 'Répondre' }).click();
	await author.getByRole('button', { name: 'Envoyer la réponse' }).click();
	await expect(author.getByText('Acceptée', { exact: true })).toBeVisible();
	await expect(versions.getByRole('button', { name: /Nombre/ })).not.toContainText('2,56 millions'); // the visitor sees it change
	await page.getByRole('button', { name: 'Avant les critiques' }).click();
	await expect(versions.getByRole('button', { name: /Nombre/ })).toContainText('2,56 millions');
	expect(broken).toEqual([]);
});

test('somebody writes a calculation, then another one a version of it', async ({ browser, request }) => {
	const [ana, ben] = [handle('ana'), handle('ben')];
	const debate = await newDebate(request, ana);
	const page = await pageAs(browser, ana);
	await page.goto(`/debates/${debate.id}/calculation`);
	await page.getByText('Write the shared calculation').click();
	const json = page.getByLabel('The calculation, in JSON');
	const example = await json.inputValue();
	await json.fill(example.replace('new_requests - homes_built', 'new_requests - homes'));
	await expect(page.getByRole('status')).toHaveText('Nothing here is called “homes”.');
	await json.fill(example);
	await expect(page.getByRole('status')).toContainText('It works: 1,500 households');
	await page.getByRole('button', { name: 'Give it to the debate' }).click();
	await expect(page.getByRole('group', { name: 'Versions of the calculation' })).toContainText('1,500 households');

	const other = await pageAs(browser, ben);
	await other.goto(`/debates/${debate.id}/calculation`);
	await other.getByRole('button', { name: 'Propose my version' }).click();
	const point = other.getByRole('region', { name: 'How it is worked out' });
	await point.getByRole('button', { name: /Homes built/ }).first().click();
	await point.getByRole('slider').fill('450');
	await point.getByText('Change this point').click();
	await point.getByLabel('Why?').fill('Two more building sites a year');
	await point.getByRole('button', { name: 'Keep in my version' }).click();
	await other.getByLabel('Name of your version').fill('Build more');
	await other.getByLabel('The answer that it gives to the question').fill('Build a hundred homes more a year');
	await other.getByRole('button', { name: 'Publish my version' }).click();
	const versions = other.getByRole('group', { name: 'Versions of the calculation' });
	await expect(versions.getByRole('button', { name: /Build more/ })).toContainText('500 households');
	await expect(versions.getByRole('button', { name: /Build more/ })).toHaveAttribute('aria-pressed', 'true');
});
