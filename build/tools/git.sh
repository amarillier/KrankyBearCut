#! /bin/sh

if [ ! -d ".git" ]
then
    git init
fi

git config user.name "Allan Marillier"
git config user.email "amarillier@gmail.com"

# git add README.md
git add --all
git commit -m "Initial checkin"
# git branch -M allanm
git remote add allanm git@github.com:amarillier/KrankyBearCut.git
git push --set-upstream allanm main
git push -u allanm
git remote -v


# git remote add tanium https://git.corp.tanium.com/ivan-marillier/KrankyBearCut
# git push --set-upstream tanium allanm
# git push tanium
# If HTTPS is hanging, try SSH (if available)
git remote set-url tanium git@git.corp.tanium.com:ivan-marillier/KrankyBearCut.git
git push tanium --verbose
